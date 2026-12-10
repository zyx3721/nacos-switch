import { useQuery } from '@tanstack/react-query';
import { Server } from 'lucide-react';
import { api, type Operation, type OperationItem } from '@/lib/api';
import { Badge, EmptyState, ErrorBox, Spinner } from '@/components/ui/primitives';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { NginxResultBadge, ResultBadge, VerifyResultBadge } from '@/components/status';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { verifyTooltip } from '@/lib/operation';

type OperationDetail = {
  operation: Operation;
  items: OperationItem[];
};

// AuditOperationDialog 展示审计日志关联批次的实例执行明细。
export function AuditOperationDialog({
  operationId,
  open,
  onOpenChange,
}: {
  operationId: number | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const query = useQuery({
    queryKey: ['audit-operation-detail', operationId],
    queryFn: () => api.get<OperationDetail>(`/api/operations/${operationId}`),
    enabled: open && operationId !== null,
  });
  const operation = query.data?.operation;
  const items = query.data?.items ?? [];
  const summary = operation
    ? `成功 ${operation.success} · 跳过 ${operation.skipped} · 失败 ${operation.failed}`
    : '';

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>实例执行明细</DialogTitle>
          <DialogDescription>
            {operation
              ? `${operation.envName} · ${operation.action === 'offline' ? '下线' : '上线'} · ${summary}`
              : '正在加载批次明细'}
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-4">
          {query.isLoading ? (
            <div className="flex items-center gap-2 py-6 text-sm text-[var(--ns-text-muted)]">
              <Spinner /> 加载实例执行明细
            </div>
          ) : query.error ? (
            <ErrorBox message={(query.error as Error).message} />
          ) : items.length === 0 ? (
            <EmptyState title="暂无实例明细" description="该批次没有记录实例执行结果" />
          ) : (
            <div className="overflow-hidden rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)]">
              <div
                className="flex items-center justify-between gap-2 border-b px-3.5 py-2.5"
                style={{ borderColor: 'var(--ns-border)' }}
              >
                <span className="flex items-center gap-2 text-xs font-semibold text-[var(--ns-text)]">
                  <span className="grid h-6 w-6 place-items-center rounded-md bg-[var(--ns-accent-soft)] text-[var(--ns-accent-strong)]">
                    <Server className="h-3.5 w-3.5" aria-hidden="true" />
                  </span>
                  实例结果
                </span>
                <Badge tone="blue">{items.length} 个</Badge>
              </div>
              <div className="ns-scroll-visible max-h-[52vh] space-y-1.5 overflow-y-auto p-2.5">
                {items.map(item => (
                  <div
                    key={item.id}
                    className="ns-instance-row flex items-center justify-between gap-3 rounded-lg px-3.5 py-3"
                  >
                    <div className="min-w-0">
                      <p className="truncate text-xs font-medium text-[var(--ns-text)]">
                        {item.serviceName}
                      </p>
                      <p className="mono mt-0.5 truncate text-[11px] text-[var(--ns-text-muted)]">
                        {item.ip}:{item.port}
                      </p>
                      {item.message ? (
                        <AppTooltip
                          label={item.message}
                          wrap
                          maxWidth={360}
                          maxHeight={180}
                          className="block min-w-0"
                        >
                          <span className="mt-1 block truncate text-[11px] text-[var(--ns-text-muted)]">
                            {item.message}
                          </span>
                        </AppTooltip>
                      ) : null}
                    </div>
                    <div className="flex shrink-0 flex-col items-end gap-1">
                      <ResultBadge result={item.result} />
                      {item.nginxResults?.length > 1 ? (
                        <div className="flex flex-col items-end gap-1">
                          {item.nginxResults.map(result => (
                            <div key={result.targetId} className="flex items-center gap-1.5">
                              <span className="truncate text-[11px] text-[var(--ns-text-muted)]">
                                {result.targetName}
                              </span>
                              <NginxResultBadge result={result.result} />
                            </div>
                          ))}
                        </div>
                      ) : item.nginxResult ? (
                        <NginxResultBadge result={item.nginxResult} />
                      ) : null}
                      {item.verifyResult || item.result === 'success' ? (
                        <AppTooltip
                          label={verifyTooltip(item)}
                          wrap
                          wrapAlign="center"
                          alignText="center"
                          maxWidth={360}
                          maxHeight={180}
                          className="block"
                        >
                          <span className="inline-flex justify-end">
                            <VerifyResultBadge result={item.verifyResult ?? ''} shape="rect" />
                          </span>
                        </AppTooltip>
                      ) : null}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </DialogBody>
        <DialogFooter>
          <Button onClick={() => onOpenChange(false)}>关闭</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
