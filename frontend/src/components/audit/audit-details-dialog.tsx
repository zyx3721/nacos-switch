import { useEffect, useState } from 'react';
import { CheckCircle2, ChevronRight, ListChecks, XCircle } from 'lucide-react';
import type { AuditEntry } from '@/lib/api';
import { auditModuleLabel, auditResultIsFailure, formatAuditTime } from '@/lib/audit';
import { Badge } from '@/components/ui/primitives';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { AuditOperationDialog } from '@/components/audit/audit-operation-dialog';

// resolveAuditOperationID 优先使用关联批次字段，并兼容历史详情中的批次 ID。
function resolveAuditOperationID(item: AuditEntry) {
  if (item.operationId > 0) return item.operationId;
  const match = /批次 ID：(\d+)/.exec(item.detail || '');
  return match ? Number(match[1]) : 0;
}

export function AuditDetailsDialog({
  item,
  onOpenChange,
}: {
  item: AuditEntry | null;
  onOpenChange: (open: boolean) => void;
}) {
  const [itemsOpen, setItemsOpen] = useState(false);
  const failed = item ? auditResultIsFailure(item.result) : false;
  const ResultIcon = failed ? XCircle : CheckCircle2;
  const operationID = item ? resolveAuditOperationID(item) : 0;

  useEffect(() => {
    setItemsOpen(false);
  }, [item?.id]);

  function handleOpenChange(open: boolean) {
    if (!open) setItemsOpen(false);
    onOpenChange(open);
  }

  return (
    <>
      <Dialog open={item !== null} onOpenChange={handleOpenChange}>
        <DialogContent className="max-w-[600px] gap-0 overflow-hidden p-0">
          <DialogHeader className="border-b border-[var(--ns-border)] px-5 py-4">
            <DialogTitle>审计详情</DialogTitle>
            <DialogDescription>{item ? formatAuditTime(item.at, true) : ''}</DialogDescription>
          </DialogHeader>
          {item ? (
            <div className="space-y-5 p-5">
              <div className="grid gap-4 sm:grid-cols-2">
                <DetailItem label="操作" value={item.action || '-'} />
                <DetailItem label="模块" value={auditModuleLabel(item.module)} />
                <DetailItem
                  label="目标"
                  value={item.target || '-'}
                  valueClassName="text-emerald-700 dark:text-emerald-300"
                />
                <DetailItem label="来源 IP" value={item.ip || '-'} mono />
                <div className="min-w-0 rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-3 py-2.5">
                  <p className="text-xs text-[var(--ns-text-muted)]">结果</p>
                  <div className="mt-1">
                    <Badge tone={failed ? 'red' : 'green'}>
                      <ResultIcon className="h-3 w-3" />
                      {failed ? '失败' : '成功'}
                    </Badge>
                  </div>
                </div>
              </div>
              <div className="rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)]/60 p-4">
                <p className="text-xs font-semibold text-[var(--ns-text-muted)]">详情</p>
                <p className="mt-2 break-all text-sm leading-6 text-[var(--ns-text)]">
                  {item.detail || '无详情'}
                </p>
              </div>
              {operationID > 0 ? (
                <button
                  type="button"
                  onClick={() => setItemsOpen(true)}
                  className="flex w-full cursor-pointer items-center justify-between gap-3 rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-4 py-3 text-left transition hover:border-[var(--ns-accent-strong)] hover:bg-[var(--ns-accent-soft)]"
                >
                  <span className="flex min-w-0 items-center gap-2 text-sm font-medium text-[var(--ns-text)]">
                    <ListChecks className="h-4 w-4 text-[var(--ns-accent-strong)]" />
                    查看实例执行明细
                  </span>
                  <ChevronRight className="h-4 w-4 shrink-0 text-[var(--ns-text-muted)]" />
                </button>
              ) : null}
            </div>
          ) : null}
        </DialogContent>
      </Dialog>
      <AuditOperationDialog
        operationId={operationID > 0 ? operationID : null}
        open={itemsOpen && item !== null}
        onOpenChange={setItemsOpen}
      />
    </>
  );
}

function DetailItem({
  label,
  value,
  mono = false,
  valueClassName = '',
}: {
  label: string;
  value: string;
  mono?: boolean;
  valueClassName?: string;
}) {
  return (
    <div className="min-w-0 rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-3 py-2.5">
      <p className="text-xs text-[var(--ns-text-muted)]">{label}</p>
      <p
        className={`mt-1 truncate text-sm ${valueClassName || 'text-[var(--ns-text)]'}${mono ? ' font-mono' : ''}`}
      >
        {value}
      </p>
    </div>
  );
}
