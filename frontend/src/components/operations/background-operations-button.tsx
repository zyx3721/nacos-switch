import { useEffect, useRef, useState, type CSSProperties } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Activity, ChevronRight, Radio, RefreshCw, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Operation, type SpugReleaseMonitor } from '@/lib/api';
import { monitorStatusLabel, restoreStatusLabel } from '@/lib/spug';
import { cn, formatTime } from '@/lib/utils';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';
import { SpugReleaseLogsDialog } from '@/components/dialogs/spug-release-logs-dialog';
import { BackgroundReleaseTasks } from '@/components/operations/background-release-tasks';
import { Button } from '@/components/ui/button';
import { Badge, EmptyState, Spinner } from '@/components/ui/primitives';
import { useOperationProgress } from '@/components/operations/operation-progress-provider';

type ActiveOperationsResponse = { items: Operation[] };
type OperationDetailResponse = { operation: Operation };
type ReleaseMonitorsResponse = { items: SpugReleaseMonitor[] };
type TaskTab = 'operations' | 'releases';

const RELEASE_TASK_LIMIT = 30;

function progressOf(operation: Operation) {
  const processed = operation.success + operation.skipped + operation.failed;
  const percent =
    operation.total > 0 ? Math.min(100, Math.round((processed / operation.total) * 100)) : 0;
  return { processed, percent };
}

function phaseOf(operation: Operation, remainingSec = operation.remainingSec): string {
  const { processed } = progressOf(operation);
  if (operation.verifyStatus === 'pending') {
    const total = operation.verifyTotalAttempts || operation.verifyMaxAttempts;
    const round = Math.max(operation.verifyRound, 1);
    const roundText = total > 0 ? `第 ${round}/${total} 轮` : '检查中';
    const remainingText = remainingSec > 0 ? ` · 剩余 ${remainingSec} 秒` : '';
    return `日志检查 · ${roundText}${remainingText}`;
  }
  return `执行中 · 已处理 ${processed}/${operation.total}`;
}

function useVerifyRemaining(operation: Operation): number {
  const pending = operation.verifyStatus === 'pending';
  const [remaining, setRemaining] = useState(operation.remainingSec);
  const lastRound = useRef(operation.verifyRound);
  const lastPhase = useRef(operation.verifyPhase);
  const lastPending = useRef(pending);

  useEffect(() => {
    if (!pending) {
      setRemaining(0);
      lastRound.current = 0;
      lastPhase.current = '';
      lastPending.current = false;
      return;
    }
    const entered = !lastPending.current;
    const roundChanged = operation.verifyRound !== lastRound.current;
    const phaseChanged = operation.verifyPhase !== lastPhase.current;
    if (entered || roundChanged || phaseChanged) {
      const next =
        operation.verifyPhase === 'buffer' && operation.verifyBufferSec > 0
          ? operation.verifyBufferSec
          : operation.verifyPhase === 'check' && operation.verifyIntervalSec > 0
            ? operation.verifyIntervalSec
            : operation.remainingSec;
      setRemaining(Math.max(0, next));
    }
    lastRound.current = operation.verifyRound;
    lastPhase.current = operation.verifyPhase;
    lastPending.current = true;
  }, [
    pending,
    operation.verifyRound,
    operation.verifyPhase,
    operation.verifyIntervalSec,
    operation.remainingSec,
  ]);

  const counting = pending && remaining > 0;
  useEffect(() => {
    if (!counting) return;
    const timer = window.setInterval(() => {
      setRemaining(value => (value > 1 ? value - 1 : 0));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [counting]);

  return pending ? remaining : 0;
}

export function BackgroundOperationsButton() {
  const queryClient = useQueryClient();
  const { openOperation } = useOperationProgress();
  const [open, setOpen] = useState(false);
  const [tab, setTab] = useState<TaskTab>('operations');
  const [logsRequestId, setLogsRequestId] = useState(0);
  const [confirmClear, setConfirmClear] = useState(false);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const previousRef = useRef<Map<number, Operation> | null>(null);
  const notifiedRef = useRef<Set<number>>(new Set());
  const previousReleaseRef = useRef<Map<number, SpugReleaseMonitor> | null>(null);
  const notifiedReleaseRef = useRef<Set<number>>(new Set());

  const activeQuery = useQuery({
    queryKey: ['active-operations'],
    queryFn: () => api.get<ActiveOperationsResponse>('/api/operations/active'),
    refetchInterval: 1000,
    refetchIntervalInBackground: false,
  });
  const releaseQuery = useQuery({
    queryKey: ['spug-release-monitors', 'background'],
    queryFn: () =>
      api.get<ReleaseMonitorsResponse>(`/api/spug/release/monitors?limit=${RELEASE_TASK_LIMIT}`),
    refetchInterval: 2000,
    refetchIntervalInBackground: false,
  });
  const clearReleases = useMutation({
    mutationFn: () => api.post<{ cleared: number }>('/api/spug/release/monitors/clear'),
    onSuccess: data => {
      setConfirmClear(false);
      toast.success(
        data.cleared > 0
          ? `已清空 ${data.cleared} 条已结束的发布联动任务`
          : '没有可清空的已结束发布联动任务'
      );
      void queryClient.invalidateQueries({ queryKey: ['spug-release-monitors'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const items = activeQuery.data?.items ?? [];
  const runningCount = items.length;
  const releaseItems = releaseQuery.data?.items ?? [];
  const activeReleaseCount = releaseItems.filter(
    item => item.releaseStatus === 'monitoring'
  ).length;
  const totalCount = runningCount + activeReleaseCount;

  const toggleOpen = () => {
    if (!open) {
      setTab(runningCount > 0 || releaseItems.length === 0 ? 'operations' : 'releases');
    }
    setOpen(!open);
  };

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false);
    };
    document.addEventListener('pointerdown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('pointerdown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  useEffect(() => {
    if (!activeQuery.data) return;
    const current = new Map(items.map(item => [item.id, item]));
    const previous = previousRef.current;
    if (previous) {
      for (const operationId of previous.keys()) {
        if (current.has(operationId) || notifiedRef.current.has(operationId)) continue;
        notifiedRef.current.add(operationId);
        void api
          .get<OperationDetailResponse>(`/api/operations/${operationId}`)
          .then(detail => {
            const operation = detail.operation;
            const message = `批次 #${operation.id} 已结束：成功 ${operation.success} · 跳过 ${operation.skipped} · 失败 ${operation.failed}`;
            if (operation.status === 'failed') toast.error(message);
            else if (operation.status === 'partial') toast.warning(message);
            else toast.success(message);
            void queryClient.invalidateQueries({ queryKey: ['instances'] });
            void queryClient.invalidateQueries({ queryKey: ['dashboard'] });
            void queryClient.invalidateQueries({ queryKey: ['audit-logs'] });
            void queryClient.invalidateQueries({ queryKey: ['active-operations'] });
          })
          .catch(() => undefined);
      }
    }
    previousRef.current = current;
  }, [activeQuery.data, items, queryClient]);

  useEffect(() => {
    if (!releaseQuery.data) return;
    const current = new Map(releaseItems.map(item => [item.id, item]));
    for (const item of releaseItems) {
      if (item.releaseStatus === 'monitoring') notifiedReleaseRef.current.delete(item.id);
    }
    const previous = previousReleaseRef.current;
    if (previous) {
      for (const [monitorId, previousItem] of previous) {
        if (previousItem.releaseStatus !== 'monitoring') continue;
        if (notifiedReleaseRef.current.has(monitorId)) continue;
        const item = current.get(monitorId);
        if (!item || item.releaseStatus === 'monitoring') continue;
        notifiedReleaseRef.current.add(monitorId);
        const message = `Spug 发布 #${item.requestId}（${item.envName || `环境 #${item.envId}`}）${monitorStatusLabel(item.releaseStatus)}，nginx ${restoreStatusLabel(item.restoreStatus)}`;
        if (item.releaseStatus === 'failed') toast.error(message);
        else if (item.releaseStatus === 'unknown' || item.restoreStatus === 'failed')
          toast.warning(message);
        else toast.success(message);
        void queryClient.invalidateQueries({ queryKey: ['instances'] });
        void queryClient.invalidateQueries({ queryKey: ['nginx-targets'] });
        void queryClient.invalidateQueries({ queryKey: ['audit-logs'] });
        void queryClient.invalidateQueries({ queryKey: ['spug-release-monitors'] });
      }
    }
    previousReleaseRef.current = current;
  }, [releaseQuery.data, releaseItems, queryClient]);

  return (
    <div ref={rootRef} className="relative">
      <AppTooltip label="后台任务" placement="bottom">
        <button
          type="button"
          onClick={toggleOpen}
          className={cn('ns-btn ns-btn-outline ns-btn-icon relative', open && 'ns-btn-active')}
          aria-label="后台任务"
          aria-expanded={open}
        >
          <Activity />
          {totalCount > 0 ? (
            <span
              key={totalCount}
              className="ns-task-count"
              aria-live="polite"
              aria-label={`${totalCount} 个后台任务`}
            >
              {totalCount > 9 ? '9+' : totalCount}
            </span>
          ) : null}
        </button>
      </AppTooltip>

      {open ? (
        <div className="ns-task-popover" role="dialog" aria-label="后台任务">
          <div
            className="flex items-center justify-between gap-3 border-b px-4 py-3"
            style={{ borderColor: 'var(--ns-border)' }}
          >
            <div>
              <p className="flex items-center gap-2 text-sm font-semibold text-[var(--ns-text)]">
                <Radio className="h-4 w-4 text-[var(--ns-accent)]" />
                后台任务
              </p>
              <p className="mt-0.5 text-[11px] text-[var(--ns-text-muted)]">
                关闭执行窗口后仍会持续运行
              </p>
            </div>
            <Badge tone={totalCount > 0 ? 'blue' : 'slate'} dot>
              {totalCount > 0 ? `${totalCount} 个任务` : '空闲'}
            </Badge>
          </div>

          <div
            className="flex items-center gap-1 border-b px-3 py-2"
            style={{ borderColor: 'var(--ns-border)' }}
          >
            <TaskTabButton
              active={tab === 'operations'}
              label="执行批次"
              count={runningCount}
              onClick={() => setTab('operations')}
            />
            <TaskTabButton
              active={tab === 'releases'}
              label="发布联动"
              count={activeReleaseCount}
              onClick={() => setTab('releases')}
              tooltip={`最多显示最近 ${RELEASE_TASK_LIMIT} 条发布联动任务`}
            />
            {tab === 'releases' ? (
              <Button
                variant="ghost"
                size="sm"
                className="ns-btn-danger-ghost ml-auto"
                onClick={() => setConfirmClear(true)}
              >
                <Trash2 />
                清空已结束
              </Button>
            ) : null}
          </div>

          <div className="ns-scroll-visible min-h-0 flex-1 overflow-y-auto p-3">
            {tab === 'operations' ? (
              activeQuery.isLoading ? (
                <div className="flex items-center justify-center gap-2 py-12 text-sm text-[var(--ns-text-muted)]">
                  <Spinner /> 加载后台任务
                </div>
              ) : activeQuery.error ? (
                <div className="flex flex-col items-center gap-3 py-10">
                  <p className="text-sm text-[var(--ns-danger)]">后台任务加载失败</p>
                  <button
                    type="button"
                    onClick={() => void activeQuery.refetch()}
                    className="ns-btn ns-btn-outline ns-btn-sm"
                  >
                    <RefreshCw /> 重新加载
                  </button>
                </div>
              ) : items.length === 0 ? (
                <EmptyState
                  title="暂无执行批次"
                  description="发起批量上下线后，可在这里继续查看执行进度"
                />
              ) : (
                <div className="space-y-2.5">
                  {items.map(operation => (
                    <OperationCard
                      key={operation.id}
                      operation={operation}
                      onOpen={() => {
                        openOperation(operation.id);
                        setOpen(false);
                      }}
                    />
                  ))}
                </div>
              )
            ) : releaseQuery.isLoading ? (
              <div className="flex items-center justify-center gap-2 py-12 text-sm text-[var(--ns-text-muted)]">
                <Spinner /> 加载发布联动任务
              </div>
            ) : releaseQuery.error ? (
              <div className="flex flex-col items-center gap-3 py-10">
                <p className="text-sm text-[var(--ns-danger)]">发布联动任务加载失败</p>
                <button
                  type="button"
                  onClick={() => void releaseQuery.refetch()}
                  className="ns-btn ns-btn-outline ns-btn-sm"
                >
                  <RefreshCw /> 重新加载
                </button>
              </div>
            ) : (
              <BackgroundReleaseTasks
                items={releaseItems}
                onOpen={requestId => {
                  setLogsRequestId(requestId);
                  setOpen(false);
                }}
              />
            )}
          </div>

          <div
            className="border-t px-4 py-2.5 text-[11px] text-[var(--ns-text-muted)]"
            style={{ borderColor: 'var(--ns-border)' }}
          >
            任务完成后会自动提示，发布联动可继续查看日志
          </div>
        </div>
      ) : null}
      <SpugReleaseLogsDialog
        open={logsRequestId > 0}
        requestId={logsRequestId}
        onOpenChange={next => {
          if (!next) setLogsRequestId(0);
        }}
      />
      <ConfirmDialog
        open={confirmClear}
        title="清空已结束的发布联动任务"
        description="只清空已结束的发布监控记录，监控中的任务不会受影响"
        detail="Spug 侧日志不会被删除，仍可在 Spug 保留期内查看；清空后顶栏后台任务不再显示这些已结束记录。"
        confirmText="清空已结束"
        busy={clearReleases.isPending}
        onOpenChange={setConfirmClear}
        onConfirm={() => clearReleases.mutate()}
      />
    </div>
  );
}

function TaskTabButton({
  active,
  label,
  count,
  onClick,
  tooltip,
}: {
  active: boolean;
  label: string;
  count: number;
  onClick: () => void;
  tooltip?: string;
}) {
  const button = (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs transition-colors',
        active
          ? 'bg-[var(--ns-control-bg)] font-medium text-[var(--ns-text)]'
          : 'text-[var(--ns-text-muted)] hover:text-[var(--ns-text)]'
      )}
    >
      {label}
      <span
        className={cn(
          'rounded-full px-1.5 py-0.5 text-[10px]',
          active
            ? 'bg-[var(--ns-accent-soft)] text-[var(--ns-accent-strong)]'
            : 'bg-[var(--ns-control-bg)]'
        )}
      >
        {count}
      </span>
    </button>
  );
  if (!tooltip) return button;
  return (
    <AppTooltip label={tooltip} placement="bottom" className="inline-flex">
      {button}
    </AppTooltip>
  );
}

function OperationCard({ operation, onOpen }: { operation: Operation; onOpen: () => void }) {
  const { processed, percent } = progressOf(operation);
  const offline = operation.action === 'offline';
  const accent = offline ? '#f59e0b' : '#10b981';
  const note = operation.note?.trim();
  const remaining = useVerifyRemaining(operation);

  return (
    <button
      type="button"
      onClick={onOpen}
      className={cn(
        'ns-task-card group w-full cursor-pointer rounded-xl p-3 text-left',
        offline && 'ns-task-card-offline'
      )}
      style={{ '--ns-task-accent': accent } as CSSProperties}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <Badge tone={offline ? 'yellow' : 'green'} dot>
            {offline ? '下线' : '上线'}
          </Badge>
          <span className="truncate text-sm font-semibold text-[var(--ns-text)]">
            {operation.envName || '-'}
          </span>
        </div>
        <span className="mono shrink-0 text-[11px] text-[var(--ns-text-muted)]">
          #{operation.id}
        </span>
      </div>

      <div className="mt-2.5 flex items-end justify-between gap-2">
        <div>
          <p className="text-[11px] text-[var(--ns-text-muted)]">
            已处理 {processed} / {operation.total}
          </p>
          <p className="mt-0.5 text-lg font-semibold leading-none text-[var(--ns-text)]">
            {percent}
            <span className="ml-0.5 text-xs font-medium text-[var(--ns-text-muted)]">%</span>
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-2 text-[11px]">
          <span className="text-[var(--ns-success)]">成功 {operation.success}</span>
          <span className="text-[var(--ns-warning)]">跳过 {operation.skipped}</span>
          <span className="text-[var(--ns-danger)]">失败 {operation.failed}</span>
        </div>
      </div>

      <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-[var(--ns-control-bg)]">
        <div
          className="h-full rounded-full transition-all duration-500"
          style={{
            width: `${percent}%`,
            background: `linear-gradient(90deg, ${accent}, color-mix(in srgb, ${accent} 55%, #3b82f6))`,
          }}
        />
      </div>

      <div className="mt-2.5 flex items-center justify-between gap-2 text-[11px] text-[var(--ns-text-muted)]">
        <span className="flex min-w-0 items-center gap-1.5">
          <span
            className="ns-task-pulse inline-block h-1.5 w-1.5 shrink-0 rounded-full"
            style={{ background: accent }}
          />
          <span className="truncate">{phaseOf(operation, remaining)}</span>
        </span>
        <span className="flex shrink-0 items-center gap-1">
          <span className="truncate">{operation.sourceIp || '-'}</span>
          <ChevronRight className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5" />
        </span>
      </div>

      {note ? (
        <p className="mt-2 truncate rounded-md bg-[var(--ns-control-bg)] px-2 py-1 text-[11px] text-[var(--ns-text-muted)]">
          备注：{note}
        </p>
      ) : null}

      <p className="mt-1.5 text-[10px] text-[var(--ns-text-muted)]">
        发起于 {formatTime(operation.startedAt)}
      </p>
    </button>
  );
}
