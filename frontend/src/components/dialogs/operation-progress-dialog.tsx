import { useEffect, useRef, useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import { RefreshCw } from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  subscribeOperation,
  type InstanceLoadResult,
  type Operation,
  type OperationItem,
} from '@/lib/api';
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
import { NginxResultBadge, ResultBadge, VerifyResultBadge } from '@/components/status';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { verifyTooltip } from '@/lib/operation';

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
      return;
    }
    setOperation(null);
    setItems([]);
    setCounts({ success: 0, skipped: 0, failed: 0, total: 0 });
    setFinished(false);
    setVerify(emptyVerify);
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
            (data.operation.verifyMaxAttempts ?? 0) > 0
              ? data.operation.action === 'offline'
                ? (data.operation.verifyMaxAttempts ?? 0) * 2
                : (data.operation.verifyMaxAttempts ?? 0)
              : 0,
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

  const showVerify = operation?.action === 'offline' || verify.status !== '' || !finished;
  const columnWidths = showVerify
    ? ['w-[17%]', 'w-[18%]', 'w-[10%]', 'w-[15%]', 'w-[14%]', 'w-[26%]']
    : ['w-[18%]', 'w-[20%]', 'w-[11%]', 'w-[18%]', 'w-[33%]'];
  const totalRounds =
    verify.totalAttempts > 0 ? verify.totalAttempts : verify.maxAttempts;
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

  return (
    <Dialog open={operationId !== null} onOpenChange={open => !open && onClose()}>
      <DialogContent wide className="max-w-[1200px]">
        <DialogHeader>
          <DialogTitle>执行进度</DialogTitle>
          <DialogDescription>
            {operation
              ? `${operation.envName} · ${operation.action === 'offline' ? '下线' : '上线'}`
              : '正在创建批次'}
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="flex min-h-0 flex-1 flex-col gap-4 overflow-hidden">
          <div>
            <div className="mb-2 flex items-center justify-between text-xs text-slate-400">
              <span>
                已处理 {processed} / {counts.total || '?'}
              </span>
              <span>
                成功 {counts.success} · 跳过 {counts.skipped} · 失败 {counts.failed}
              </span>
            </div>
            <div className="h-2 overflow-hidden rounded-full bg-slate-800">
              <div
                className="h-full rounded-full bg-blue-500/60 transition-all"
                style={{ width: `${percent}%` }}
              />
            </div>
          </div>
          {operation?.message && finished ? (
            <div
              className={`rounded-lg border px-3 py-2 text-sm ${
                operation.status === 'success'
                  ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200'
                  : operation.status === 'failed'
                    ? 'border-red-500/30 bg-red-500/10 text-red-200'
                    : 'border-amber-500/30 bg-amber-500/10 text-amber-200'
              }`}
            >
              {operation.message}
            </div>
          ) : null}
          {verify.status === 'pending' ? (
            <div className="rounded-lg border border-[var(--ns-border)] bg-[var(--ns-accent-soft)] px-3 py-2 text-sm text-[var(--ns-info)]">
              {verifyHint}
            </div>
          ) : null}
          {verify.status && verify.status !== 'pending' && verify.message ? (
            <div
              className={`rounded-lg border px-3 py-2 text-sm ${
                verify.status === 'passed'
                  ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200'
                  : verify.status === 'failed'
                    ? 'border-red-500/30 bg-red-500/10 text-red-200'
                    : verify.status === 'skipped'
                      ? 'border-sky-500/30 bg-sky-500/10 text-slate-300'
                      : 'border-amber-500/30 bg-amber-500/10 text-amber-200'
              }`}
            >
              {verify.message}
            </div>
          ) : null}
          <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-lg border border-slate-800">
            <div className="bg-[var(--ns-table-head-bg)] pr-2.5">
              <table className="ns-progress-table w-full table-fixed text-center text-sm">
                <colgroup>
                  {columnWidths.map((width, index) => (
                    <col key={index} className={width} />
                  ))}
                </colgroup>
                <thead className="text-xs uppercase tracking-wide text-slate-500">
                  <tr>
                    <th className="px-4 py-2 font-medium">服务</th>
                    <th className="px-4 py-2 font-medium">地址</th>
                    <th className="px-4 py-2 font-medium">结果</th>
                    <th className="px-4 py-2 font-medium">nginx</th>
                    {showVerify ? <th className="px-4 py-2 font-medium">日志检查</th> : null}
                    <th className="px-4 py-2 font-medium">说明</th>
                  </tr>
                </thead>
              </table>
            </div>
            <div className="ns-scroll-visible min-h-0 flex-1 overflow-y-auto [scrollbar-gutter:stable]">
              <table className="ns-progress-table w-full table-fixed text-center text-sm">
                <colgroup>
                  {columnWidths.map((width, index) => (
                    <col key={index} className={width} />
                  ))}
                </colgroup>
                <tbody className="divide-y divide-slate-800/70">
                  {items.map(item => (
                    <tr key={item.id}>
                      <td className="px-4 py-2">
                        <AppTooltip
                          label={item.serviceName}
                          wrap
                          wrapAlign="center"
                          alignText="center"
                          maxWidth={360}
                          className="block"
                        >
                          <span className="mono mx-auto block max-w-full truncate text-sm text-[var(--ns-text)]">
                            {item.serviceName}
                          </span>
                        </AppTooltip>
                      </td>
                      <td className="px-4 py-2">
                        <AppTooltip
                          label={`${item.ip}:${item.port}`}
                          wrap
                          wrapAlign="center"
                          alignText="center"
                          maxWidth={260}
                          className="block"
                        >
                          <span className="mono mx-auto block max-w-full truncate text-sm text-[var(--ns-text)]">
                            {item.ip}:{item.port}
                          </span>
                        </AppTooltip>
                      </td>
                      <td className="px-4 py-2">
                        <ResultBadge result={item.result} />
                      </td>
                      <td className="px-4 py-2">
                        {item.nginxResults?.length > 1 ? (
                          <div className="mx-auto flex max-w-full flex-col items-center gap-1">
                            {item.nginxResults.map(result => (
                              <div
                                key={result.targetId}
                                className="flex max-w-full items-center gap-1.5"
                              >
                                <span className="truncate text-[11px] text-[var(--ns-text-muted)]">
                                  {result.targetName}
                                </span>
                                <NginxResultBadge result={result.result} shape="rect" />
                              </div>
                            ))}
                          </div>
                        ) : (
                          <NginxResultBadge result={item.nginxResult} shape="rect" />
                        )}
                      </td>
                      {showVerify ? (
                        <td className="px-4 py-2">
                          {item.verifyResult || item.result === 'success' ? (
                            <AppTooltip
                              label={verifyTooltip(item)}
                              wrap
                              wrapAlign="center"
                              alignText="center"
                              maxWidth={360}
                              maxHeight={200}
                              className="block"
                            >
                              <span className="inline-flex justify-center">
                                <VerifyResultBadge result={item.verifyResult ?? ''} shape="rect" />
                              </span>
                            </AppTooltip>
                          ) : (
                            <span className="text-sm text-slate-500">-</span>
                          )}
                        </td>
                      ) : null}
                      <td className="px-4 py-2">
                        <AppTooltip
                          label={item.message || '-'}
                          wrap
                          wrapAlign="center"
                          alignText="center"
                          maxWidth={420}
                          maxHeight={200}
                          className="block"
                        >
                          <span className="mx-auto block max-w-full truncate text-sm text-[var(--ns-text)]">
                            {item.message || '-'}
                          </span>
                        </AppTooltip>
                      </td>
                    </tr>
                  ))}
                  {items.length === 0 ? (
                    <tr>
                      <td
                        colSpan={showVerify ? 6 : 5}
                        className="px-4 py-8 text-center text-sm text-slate-500"
                      >
                        等待执行结果...
                      </td>
                    </tr>
                  ) : null}
                </tbody>
              </table>
            </div>
          </div>
        </DialogBody>
        <DialogFooter>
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
            {finished
              ? '完成'
              : verify.status === 'pending'
                ? '关闭窗口（后台继续检查日志）'
                : '关闭窗口（后台继续执行）'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
