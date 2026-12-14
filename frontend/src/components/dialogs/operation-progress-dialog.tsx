import { useEffect, useRef, useState, type CSSProperties } from 'react';
import { useMutation } from '@tanstack/react-query';
import { Activity, RefreshCw } from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  subscribeOperation,
  type InstanceLoadResult,
  type Operation,
  type OperationItem,
} from '@/lib/api';
import { cn } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Badge } from '@/components/ui/primitives';
import { OperationStatusBadge } from '@/components/status';
import { OperationProgressTable } from '@/components/operations/operation-progress-table';

const emptyVerify = {
  status: '',
  message: '',
  remaining: 0,
  phase: '',
  round: 0,
  maxAttempts: 0,
  totalAttempts: 0,
  intervalSec: 0,
  bufferSec: 0,
};

type StatFilter = 'total' | 'success' | 'skipped' | 'failed';

export function OperationProgressDialog({
  operationId,
  onRetry,
  onClose,
  onVerified,
}: {
  operationId: number | null;
  onRetry: (operationId: number) => void;
  onClose: () => void;
  onVerified: () => void;
}) {
  const [operation, setOperation] = useState<Operation | null>(null);
  const [items, setItems] = useState<OperationItem[]>([]);
  const [counts, setCounts] = useState({ success: 0, skipped: 0, failed: 0, total: 0 });
  const [finished, setFinished] = useState(false);
  const [verify, setVerify] = useState(emptyVerify);
  const [statFilter, setStatFilter] = useState<StatFilter | null>(null);
  const onVerifiedRef = useRef(onVerified);

  useEffect(() => {
    onVerifiedRef.current = onVerified;
  }, [onVerified]);

  useEffect(() => {
    if (!operationId) {
      setOperation(null);
      setItems([]);
      setCounts({ success: 0, skipped: 0, failed: 0, total: 0 });
      setFinished(false);
      setVerify(emptyVerify);
      setStatFilter(null);
      return;
    }
    setOperation(null);
    setItems([]);
    setCounts({ success: 0, skipped: 0, failed: 0, total: 0 });
    setFinished(false);
    setVerify(emptyVerify);
    setStatFilter(null);
    const unsubscribe = subscribeOperation(operationId, event => {
      if (event.type === 'snapshot') {
        const data = event.data as {
          operation: Operation;
          items: OperationItem[];
        };
        setOperation(data.operation);
        setItems(data.items ?? []);
        setCounts({
          success: data.operation.success,
          skipped: data.operation.skipped,
          failed: data.operation.failed,
          total: data.operation.total,
        });
        setVerify({
          status: data.operation.verifyStatus ?? '',
          message: data.operation.verifyMessage ?? '',
          remaining: data.operation.remainingSec ?? 0,
          phase: data.operation.verifyPhase ?? '',
          round: data.operation.verifyRound ?? 0,
          maxAttempts: data.operation.verifyMaxAttempts ?? 0,
          totalAttempts:
            data.operation.verifyTotalAttempts ?? data.operation.verifyMaxAttempts ?? 0,
          intervalSec: data.operation.verifyIntervalSec ?? 0,
          bufferSec: data.operation.verifyBufferSec ?? 0,
        });
        setFinished(data.operation.status !== 'running');
        return;
      }
      if (event.type === 'item_finished') {
        const data = event.data as {
          item: OperationItem;
          success: number;
          skipped: number;
          failed: number;
          total: number;
        };
        setItems(previous =>
          previous.some(item => item.id === data.item.id) ? previous : [...previous, data.item]
        );
        setCounts({
          success: data.success,
          skipped: data.skipped,
          failed: data.failed,
          total: data.total,
        });
        return;
      }
      if (event.type === 'operation_verifying') {
        const data = event.data as {
          phase?: string;
          round?: number;
          maxAttempts?: number;
          totalAttempts?: number;
          intervalSec?: number;
          bufferSec?: number;
          delaySec?: number;
          remainingSec?: number;
        };
        setVerify(previous => ({
          ...previous,
          status: 'pending',
          message: '',
          remaining: data.remainingSec ?? data.delaySec ?? 0,
          phase: data.phase ?? 'check',
          round: data.round ?? previous.round,
          maxAttempts: data.maxAttempts ?? previous.maxAttempts,
          totalAttempts: data.totalAttempts ?? previous.totalAttempts,
          intervalSec: data.intervalSec ?? previous.intervalSec,
          bufferSec: data.bufferSec ?? previous.bufferSec,
        }));
        return;
      }
      if (event.type === 'operation_verify_round') {
        const data = event.data as {
          round?: number;
          maxAttempts?: number;
          totalAttempts?: number;
          items?: Array<{
            itemId: number;
            result: string;
            message: string;
            round?: number;
            path?: string;
          }>;
        };
        if (data.items) {
          const updates = new Map(data.items.map(item => [item.itemId, item]));
          setItems(previous =>
            previous.map(item => {
              const update = updates.get(item.id);
              return update
                ? {
                    ...item,
                    verifyResult: update.result,
                    verifyMessage: update.message,
                    verifyRound: update.round ?? 0,
                    verifyPath: update.path ?? '',
                  }
                : item;
            })
          );
        }
        setVerify(previous => ({
          ...previous,
          round: data.round ?? previous.round,
          maxAttempts: data.maxAttempts ?? previous.maxAttempts,
          totalAttempts: data.totalAttempts ?? previous.totalAttempts,
        }));
        return;
      }
      if (event.type === 'operation_verified') {
        const data = event.data as {
          status?: string;
          message?: string;
          items?: Array<{
            itemId: number;
            result: string;
            message: string;
            round?: number;
            path?: string;
          }>;
        };
        setVerify({
          ...emptyVerify,
          status: data.status ?? '',
          message: data.message ?? '',
        });
        if (data.items) {
          const updates = new Map(data.items.map(item => [item.itemId, item]));
          setItems(previous =>
            previous.map(item => {
              const update = updates.get(item.id);
              return update
                ? {
                    ...item,
                    verifyResult: update.result,
                    verifyMessage: update.message,
                    verifyRound: update.round ?? 0,
                    verifyPath: update.path ?? '',
                  }
                : item;
            })
          );
        }
        onVerifiedRef.current();
        return;
      }
      if (event.type === 'operation_finished') {
        const data = event.data as {
          status: string;
          message: string;
          success: number;
          skipped: number;
          failed: number;
          total: number;
          verifyStatus?: string;
          verifyMessage?: string;
        };
        setOperation(previous =>
          previous
            ? {
                ...previous,
                status: data.status,
                message: data.message,
                success: data.success,
                skipped: data.skipped,
                failed: data.failed,
              }
            : previous
        );
        setCounts({
          success: data.success,
          skipped: data.skipped,
          failed: data.failed,
          total: data.total,
        });
        setVerify(previous => ({
          ...previous,
          status: data.verifyStatus ?? previous.status,
          message: data.verifyMessage ?? previous.message,
          remaining: 0,
        }));
        setFinished(true);
        onVerifiedRef.current();
      }
    });
    return unsubscribe;
  }, [operationId]);

  const counting = verify.status === 'pending' && verify.remaining > 0;
  useEffect(() => {
    if (!counting) return;
    const timer = window.setInterval(() => {
      setVerify(previous => ({
        ...previous,
        remaining: previous.remaining > 1 ? previous.remaining - 1 : 0,
      }));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [counting]);

  const processed = counts.success + counts.skipped + counts.failed;
  const percent = counts.total > 0 ? Math.round((processed / counts.total) * 100) : 0;

  const retryMutation = useMutation({
    mutationFn: async () => {
      if (!operation) throw new Error('批次信息尚未加载');
      const failedKeys = new Set(
        items
          .filter(item => item.result === 'failed')
          .map(item => `${item.serviceName}|${item.ip}|${item.port}`)
      );
      if (failedKeys.size === 0) throw new Error('没有失败项');
      const loaded = await api.get<InstanceLoadResult>(
        `/api/environments/${operation.envId}/instances`
      );
      const instances = loaded.instances.filter(instance =>
        failedKeys.has(`${instance.serviceName}|${instance.ip}|${instance.port}`)
      );
      if (instances.length === 0) {
        throw new Error('未找到失败实例的最新数据，请刷新实例列表后重试');
      }
      return api.post<{ operationId: number }>('/api/operations', {
        envId: operation.envId,
        action: operation.action,
        instances,
        nginxTargetIds: operation.nginxTargetIds?.length
          ? operation.nginxTargetIds
          : operation.nginxTargetId
            ? [operation.nginxTargetId]
            : [],
        forceNginx: true,
        note: '重试失败项',
      });
    },
    onSuccess: result => {
      toast.success('已对执行失败的服务发起重试');
      onRetry(result.operationId);
    },
    onError: error => toast.error((error as Error).message),
  });

  const totalRounds = verify.totalAttempts > 0 ? verify.totalAttempts : verify.maxAttempts;
  const roundLabel =
    totalRounds > 0 ? `第 ${Math.max(verify.round, 1)}/${totalRounds} 轮` : '日志检查';
  const silenceHint =
    operation?.action === 'offline' && verify.maxAttempts > 0
      ? `，需连续 ${verify.maxAttempts} 轮静默`
      : '';
  const verifyHint =
    verify.phase === 'buffer'
      ? `实例已下线，等待 ${verify.remaining} 秒后开始检查日志`
      : verify.remaining > 0
        ? `${operation?.action === 'online' ? '实例已上线，' : ''}${roundLabel}，等待 ${verify.remaining} 秒后检查日志${silenceHint}`
        : `正在检查日志（${roundLabel}${silenceHint}）`;
  const offline = operation?.action === 'offline';
  const filteredItems =
    statFilter && statFilter !== 'total' ? items.filter(item => item.result === statFilter) : items;
  const toggleStat = (filter: StatFilter) => {
    setStatFilter(current => (current === filter ? null : filter));
  };

  return (
    <Dialog open={operationId !== null} onOpenChange={open => !open && onClose()}>
      <DialogContent wide className="h-[88vh] max-h-[860px] max-w-[1160px]">
        <DialogHeader>
          <div className="flex flex-wrap items-center gap-2 pr-2">
            <DialogTitle>{finished ? '执行结果' : '执行进度'}</DialogTitle>
            {operation ? (
              <Badge tone={offline ? 'yellow' : 'green'} dot>
                {offline ? '批量下线' : '批量上线'}
              </Badge>
            ) : null}
            {operation ? <OperationStatusBadge status={operation.status} /> : null}
          </div>
          <DialogDescription>
            {operation
              ? `${operation.envName} · 批次 #${operation.id} · 发起 ${operation.sourceIp || '-'}`
              : '正在创建批次'}
            {operation?.note ? ` · 备注 ${operation.note}` : ''}
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="flex min-h-0 flex-1 flex-col gap-4 overflow-hidden">
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <SummaryTile
              label="实例总数"
              value={counts.total || '?'}
              color="var(--ns-info)"
              active={statFilter === 'total'}
              onClick={() => toggleStat('total')}
            />
            <SummaryTile
              label="成功"
              value={counts.success}
              color="var(--ns-success)"
              active={statFilter === 'success'}
              onClick={() => toggleStat('success')}
            />
            <SummaryTile
              label="跳过"
              value={counts.skipped}
              color="var(--ns-warning)"
              active={statFilter === 'skipped'}
              onClick={() => toggleStat('skipped')}
            />
            <SummaryTile
              label="失败"
              value={counts.failed}
              color="var(--ns-danger)"
              active={statFilter === 'failed'}
              onClick={() => toggleStat('failed')}
            />
          </div>
          <div>
            <div className="mb-2 flex items-center justify-between text-xs text-[var(--ns-text-muted)]">
              <span>
                已处理 {processed} / {counts.total || '?'}
              </span>
              <span>{percent}%</span>
            </div>
            <div className="h-2.5 overflow-hidden rounded-full bg-[var(--ns-control-bg)]">
              <div
                className="h-full rounded-full bg-[linear-gradient(90deg,#3b82f6,#06b6d4)] transition-all duration-500"
                style={{ width: `${percent}%` }}
              />
            </div>
          </div>
          {operation?.message && finished ? (
            <div
              className={
                operation.status === 'success'
                  ? 'ns-operation-banner ns-operation-banner-success'
                  : operation.status === 'failed'
                    ? 'ns-operation-banner ns-operation-banner-danger'
                    : 'ns-operation-banner ns-operation-banner-warning'
              }
            >
              {operation.message}
            </div>
          ) : null}
          {verify.status === 'pending' ? (
            <div className="ns-operation-banner ns-operation-banner-info">{verifyHint}</div>
          ) : null}
          {verify.status && verify.status !== 'pending' && verify.message ? (
            <div
              className={
                verify.status === 'passed'
                  ? 'ns-operation-banner ns-operation-banner-success'
                  : verify.status === 'failed'
                    ? 'ns-operation-banner ns-operation-banner-danger'
                    : verify.status === 'skipped'
                      ? 'ns-operation-banner ns-operation-banner-info'
                      : 'ns-operation-banner ns-operation-banner-warning'
              }
            >
              {verify.message}
            </div>
          ) : null}
          <OperationProgressTable
            items={filteredItems}
            emptyText={items.length === 0 ? '等待执行结果' : '当前筛选条件下暂无结果'}
          />
        </DialogBody>
        <DialogFooter className="flex-wrap">
          <span className="mr-auto flex items-center gap-1.5 text-xs text-[var(--ns-text-muted)]">
            <Activity className="h-3.5 w-3.5" />
            关闭后可在顶栏「后台任务」继续查看
          </span>
          {finished && counts.failed > 0 ? (
            <Button
              variant="danger"
              onClick={() => retryMutation.mutate()}
              disabled={retryMutation.isPending}
            >
              <RefreshCw /> 重试失败项
            </Button>
          ) : null}
          <Button
            variant={finished ? 'primary' : verify.status === 'pending' ? 'warning' : 'outline'}
            onClick={onClose}
          >
            {finished ? '完成' : verify.status === 'pending' ? '后台继续检查' : '后台继续执行'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function SummaryTile({
  label,
  value,
  color,
  active,
  onClick,
}: {
  label: string;
  value: number | string;
  color: string;
  active: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      aria-label={`按${label}筛选`}
      onClick={onClick}
      className={cn('ns-operation-stat', active && 'ns-operation-stat-active')}
      style={{ '--ns-stat-color': color } as CSSProperties}
    >
      <span className="text-[11px] text-[var(--ns-text-muted)]">{label}</span>
      <strong className="text-xl font-semibold leading-none" style={{ color }}>
        {value}
      </strong>
    </button>
  );
}
