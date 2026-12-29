import { useState } from 'react';
import { SlidersHorizontal } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { BatchPlanAdjustDialog } from '@/components/dialogs/batch-plan-adjust-dialog';

export function BatchPlanAdjustAction({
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
      : '查看并手动调整服务的分批进度';

  return (
    <>
      <AppTooltip label={tooltipLabel}>
        <Button
          variant="outline"
          className="ns-btn-accent-outline"
          onClick={() => setOpen(true)}
          disabled={disabled}
        >
          <SlidersHorizontal /> 调整批次
        </Button>
      </AppTooltip>
      <BatchPlanAdjustDialog
        open={open}
        environmentId={environmentId}
        environmentName={environmentName}
        onOpenChange={setOpen}
      />
    </>
  );
}
