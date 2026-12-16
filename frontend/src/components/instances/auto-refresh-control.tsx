import { AppTooltip } from '@/components/feedback/app-tooltip';
import { formatErrorMessage } from '@/lib/error-message';
import { instanceAutoRefreshMs } from '@/lib/use-instance-auto-refresh';
import { Spinner, Switch } from '@/components/ui/primitives';

export function InstanceAutoRefreshControl({
  enabled,
  fetching,
  error,
  hasData,
  onChange,
}: {
  enabled: boolean;
  fetching: boolean;
  error: unknown;
  hasData: boolean;
  onChange: (next: boolean) => void;
}) {
  const failed = Boolean(error && hasData);
  return (
    <div className="flex h-10 items-center gap-2 rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-3 text-xs text-[var(--ns-text-muted)]">
      <Switch checked={enabled} onChange={onChange} label="自动刷新实例" />
      <span className="whitespace-nowrap">自动刷新</span>
      {failed ? (
        <AppTooltip
          label={formatErrorMessage(error, '刷新失败')}
          wrap
          placement="bottom"
          maxWidth={360}
          maxHeight={200}
        >
          <span className="cursor-help whitespace-nowrap text-[var(--ns-warning)]">刷新失败</span>
        </AppTooltip>
      ) : (
        <span className="whitespace-nowrap">
          {enabled ? `${Math.round(instanceAutoRefreshMs / 1000)} 秒` : '已关闭'}
        </span>
      )}
      {fetching ? <Spinner className="h-3.5 w-3.5" /> : null}
    </div>
  );
}
