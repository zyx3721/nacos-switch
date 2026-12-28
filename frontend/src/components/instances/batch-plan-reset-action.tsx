import { useState } from 'react';
import { RotateCcw } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { BatchPlanResetDialog } from '@/components/dialogs/batch-plan-reset-dialog';

export function BatchPlanResetAction({
  environmentId,
  environmentName,
  enabled,
}: {
  environmentId: number | null;
  environmentName: string;
  enabled: boolean;
}) {
  const [open, setOpen] = useState(false);
  const disabled = !environmentId || !enabled;
  const tooltipLabel = !environmentId
    ? '请先选择环境'
    : !enabled
      ? '当前环境未配置实例分批计划'
      : '将非初始状态的服务批次恢复为第 1 批可操作';

  return (
    <>
      <AppTooltip label={tooltipLabel}>
        <Button
          variant="outline"
          className="ns-btn-accent-outline"
          onClick={() => setOpen(true)}
          disabled={disabled}
        >
          <RotateCcw /> 恢复批次
        </Button>
      </AppTooltip>
      <BatchPlanResetDialog
        open={open}
        environmentId={environmentId}
        environmentName={environmentName}
        onOpenChange={setOpen}
      />
    </>
  );
}
