import { AlertTriangle, CheckCircle2 } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';

export function ConfirmDialog({
  open,
  title,
  description,
  detail,
  confirmText = '确认删除',
  tone = 'danger',
  busy,
  onOpenChange,
  onConfirm,
}: {
  open: boolean;
  title: string;
  description: string;
  detail?: string;
  confirmText?: string;
  tone?: 'danger' | 'success';
  busy?: boolean;
  onOpenChange: (open: boolean) => void;
  onConfirm: () => void;
}) {
  const Icon = tone === 'success' ? CheckCircle2 : AlertTriangle;
  const iconClassName =
    tone === 'success'
      ? 'bg-emerald-500/10 text-[var(--ns-success)]'
      : 'bg-red-500/10 text-[var(--ns-danger)]';

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-md">
        <div className="flex items-center gap-3 px-6 pt-6">
          <span
            className={`grid h-10 w-10 shrink-0 place-items-center rounded-xl ${iconClassName}`}
          >
            <Icon size={20} aria-hidden="true" />
          </span>
          <div className="min-w-0 flex-1 space-y-1">
            <DialogTitle className="text-lg">{title}</DialogTitle>
            <DialogDescription className="leading-5">{description}</DialogDescription>
          </div>
        </div>
        {detail ? (
          <p className="px-6 pt-4 text-sm leading-6 text-[var(--ns-text)]">{detail}</p>
        ) : null}
        <div className="flex items-center justify-end gap-2 px-6 pb-6 pt-4">
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button
            type="button"
            variant={tone === 'success' ? 'success' : 'danger'}
            disabled={busy}
            onClick={onConfirm}
          >
            {busy ? '处理中...' : confirmText}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
