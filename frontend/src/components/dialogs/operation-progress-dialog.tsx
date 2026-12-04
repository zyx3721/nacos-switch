import { useEffect, useState } from 'react';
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
import { NginxResultBadge, ResultBadge } from '@/components/status';
import { AppTooltip } from '@/components/feedback/app-tooltip';

export function OperationProgressDialog({
  operationId,
  onRetry,
  onClose,
}: {
  operationId: number | null;
  onRetry: (operationId: number) => void;
  onClose: () => void;
}) {
  const [operation, setOperation] = useState<Operation | null>(null);
  const [items, setItems] = useState<OperationItem[]>([]);
  const [counts, setCounts] = useState({ success: 0, skipped: 0, failed: 0, total: 0 });
  const [finished, setFinished] = useState(false);

  useEffect(() => {
    if (!operationId) {
      setOperation(null);
      setItems([]);
      setCounts({ success: 0, skipped: 0, failed: 0, total: 0 });
      setFinished(false);
      return;
    }
    setOperation(null);
    setItems([]);
    setCounts({ success: 0, skipped: 0, failed: 0, total: 0 });
    setFinished(false);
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
      if (event.type === 'operation_finished') {
        const data = event.data as {
          status: string;
          message: string;
          success: number;
          skipped: number;
          failed: number;
          total: number;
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
        setFinished(true);
      }
    });
    return unsubscribe;
  }, [operationId]);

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
        nginxTargetId: operation.nginxTargetId,
        note: '重试失败项',
      });
    },
    onSuccess: result => {
      toast.success('已对执行失败的服务发起重试');
      onRetry(result.operationId);
    },
    onError: error => toast.error((error as Error).message),
  });

  return (
    <Dialog open={operationId !== null} onOpenChange={open => !open && onClose()}>
      <DialogContent wide>
        <DialogHeader>
          <DialogTitle>执行进度</DialogTitle>
          <DialogDescription>
            {operation
              ? `${operation.envName} · ${operation.action === 'offline' ? '下线' : '上线'}`
              : '正在创建批次'}
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-4">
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
          <div className="overflow-hidden rounded-lg border border-slate-800">
            <div className="bg-[var(--ns-table-head-bg)] pr-2.5">
              <table className="ns-progress-table w-full table-fixed text-center text-sm">
                <colgroup>
                  <col className="w-[20%]" />
                  <col className="w-[22%]" />
                  <col className="w-[14%]" />
                  <col className="w-[12%]" />
                  <col className="w-[32%]" />
                </colgroup>
                <thead className="text-xs uppercase tracking-wide text-slate-500">
                  <tr>
                    <th className="px-4 py-2 font-medium">服务</th>
                    <th className="px-4 py-2 font-medium">地址</th>
                    <th className="px-4 py-2 font-medium">结果</th>
                    <th className="px-4 py-2 font-medium">nginx</th>
                    <th className="px-4 py-2 font-medium">说明</th>
                  </tr>
                </thead>
              </table>
            </div>
            <div className="ns-scroll-visible max-h-[46vh] overflow-y-auto [scrollbar-gutter:stable]">
              <table className="ns-progress-table w-full table-fixed text-center text-sm">
                <colgroup>
                  <col className="w-[20%]" />
                  <col className="w-[22%]" />
                  <col className="w-[14%]" />
                  <col className="w-[12%]" />
                  <col className="w-[32%]" />
                </colgroup>
                <tbody className="divide-y divide-slate-800/70">
                  {items.map(item => (
                    <tr key={item.id}>
                      <td className="px-4 py-2">
                        <span className="mono mx-auto block max-w-full truncate text-sm text-[var(--ns-text)]">
                          {item.serviceName}
                        </span>
                      </td>
                      <td className="px-4 py-2">
                        <span className="mono mx-auto block max-w-full truncate text-sm text-[var(--ns-text)]">
                          {item.ip}:{item.port}
                        </span>
                      </td>
                      <td className="px-4 py-2">
                        <ResultBadge result={item.result} />
                      </td>
                      <td className="px-4 py-2">
                        <NginxResultBadge result={item.nginxResult} shape="rect" />
                      </td>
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
                      <td colSpan={5} className="px-4 py-8 text-center text-sm text-slate-500">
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
          <Button variant={finished ? 'primary' : 'outline'} onClick={onClose}>
            {finished ? '完成' : '关闭窗口（后台继续执行）'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
