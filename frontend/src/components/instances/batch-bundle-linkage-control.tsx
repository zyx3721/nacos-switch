import { Link2, Unlink2 } from 'lucide-react';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { Button } from '@/components/ui/button';

export function BatchBundleLinkageControl({
  environmentId,
  hasBatchPlan,
  hasBatchBundles,
  enabled,
  onChange,
}: {
  environmentId: number | null;
  hasBatchPlan: boolean;
  hasBatchBundles: boolean;
  enabled: boolean;
  onChange: (next: boolean) => void;
}) {
  const disabled = !environmentId || !hasBatchPlan || !hasBatchBundles;
  const active = enabled && !disabled;
  const tooltipLabel = !environmentId
    ? '请先选择环境'
    : !hasBatchPlan
      ? '当前环境未配置实例分批计划'
      : !hasBatchBundles
        ? '当前环境未配置分批联动组'
        : active
          ? '点击禁用实例联动组，恢复原实例选择方式'
          : '点击启用实例联动组，勾选时联动同组服务当前批次';

  return (
    <AppTooltip label={tooltipLabel}>
      <Button
        variant="outline"
        className={
          disabled ? 'ns-btn-accent-outline' : active ? 'ns-btn-danger' : 'ns-btn-success-soft'
        }
        disabled={disabled}
        aria-pressed={active}
        onClick={() => onChange(!enabled)}
      >
        {active ? <Unlink2 /> : <Link2 />} {active ? '禁用联动组' : '启用联动组'}
      </Button>
    </AppTooltip>
  );
}
