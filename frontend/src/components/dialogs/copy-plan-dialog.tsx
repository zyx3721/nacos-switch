import { Copy, Layers } from 'lucide-react';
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

export function CopyPlanDialog({
  open,
  environmentName,
  onOpenChange,
  onChoose,
}: {
  open: boolean;
  environmentName: string;
  onOpenChange: (open: boolean) => void;
  onChoose: (copyBatchPlan: boolean) => void;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Copy className="h-4 w-4 text-[var(--ns-accent-strong)]" />
            复制环境
          </DialogTitle>
          <DialogDescription>{environmentName || '当前环境'} 已配置实例分批计划</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <div className="rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)] p-4 text-sm text-[var(--ns-text)]">
            分批计划包含实例地址，通常只适用于当前环境。复制到新环境后请核对地址并重新测试连接。
          </div>
        </DialogBody>
        <DialogFooter className="flex-wrap">
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button variant="outline" onClick={() => onChoose(false)}>
            仅复制环境
          </Button>
          <Button onClick={() => onChoose(true)}>
            <Layers /> 复制环境与分批计划
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
