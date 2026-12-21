import { ExternalLink } from 'lucide-react';
import type { SpugCreateResult, SpugReleaseMonitor } from '@/lib/api';
import {
  monitorStatusLabel,
  monitorTone,
  restoreStatusLabel,
  restoreTone,
  spugRequestTone,
} from '@/lib/spug';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { Button } from '@/components/ui/button';
import { Badge, Spinner } from '@/components/ui/primitives';

export function SpugReleaseResult({
  result,
  monitors,
  refreshing,
  retrying,
  onOpenLogs,
  onRetry,
}: {
  result: SpugCreateResult;
  monitors: Map<number, SpugReleaseMonitor>;
  refreshing: boolean;
  retrying: boolean;
  onOpenLogs: (requestId: number) => void;
  onRetry: (requestId: number) => void;
}) {
  return (
    <div className="space-y-3 rounded-xl border border-[var(--ns-border)] bg-[var(--ns-surface-soft)] p-4">
      <div className="flex flex-wrap items-center gap-2">
        <p className="text-sm font-medium text-[var(--ns-text)]">发布申请已创建</p>
        <Badge tone="blue">{result.batchId}</Badge>
        {refreshing ? <Spinner /> : null}
      </div>
      {(result.links ?? []).map(link => {
        const monitor = monitors.get(link.requestId);
        return (
          <div
            key={`${link.deployId}-${link.requestId}`}
            className="space-y-2 rounded-lg border border-[var(--ns-border)] bg-[var(--ns-surface)] p-3"
          >
            <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--ns-text-muted)]">
              <span className="font-medium text-[var(--ns-text)]">{link.serviceName}</span>
              <Badge tone={spugRequestTone(link.status)}>
                {link.requestId > 0 ? `#${link.requestId}` : '待确认'}
              </Badge>
              {link.executed ? <Badge tone="blue">已触发发布</Badge> : null}
              <span>主机 {link.hostIds.length} 台</span>
              {link.url ? (
                <a
                  className="inline-flex items-center gap-1 text-[var(--ns-accent-strong)]"
                  href={link.url}
                  target="_blank"
                  rel="noreferrer"
                >
                  打开 Spug <ExternalLink size={12} />
                </a>
              ) : null}
            </div>
            {monitor ? (
              <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--ns-text-muted)]">
                <Badge tone={monitorTone(monitor.releaseStatus)}>
                  发布：{monitorStatusLabel(monitor.releaseStatus)}
                </Badge>
                <Badge tone={restoreTone(monitor.restoreStatus)}>
                  nginx：{restoreStatusLabel(monitor.restoreStatus, monitor.releaseStatus)}
                </Badge>
                {monitor.attempts > 0 ? <span>已轮询 {monitor.attempts} 次</span> : null}
                {monitor.lastError ? (
                  <AppTooltip
                    label={monitor.lastError}
                    wrap
                    placement="top"
                    maxWidth={520}
                    maxHeight={260}
                    className="min-w-0 max-w-full"
                  >
                    <span className="block max-w-full cursor-help truncate text-[var(--ns-danger)]">
                      {monitor.lastError}
                    </span>
                  </AppTooltip>
                ) : null}
              </div>
            ) : null}
            {link.warning ? (
              <p className="text-xs text-[var(--ns-warning)]">{link.warning}</p>
            ) : null}
            <div className="flex flex-wrap items-center gap-2">
              {link.requestId > 0 ? (
                <Button size="sm" variant="outline" onClick={() => onOpenLogs(link.requestId)}>
                  查看日志
                </Button>
              ) : null}
              {monitor?.releaseStatus === 'failed' ? (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => onRetry(link.requestId)}
                  disabled={retrying}
                >
                  {retrying ? <Spinner /> : null}
                  补偿重试
                </Button>
              ) : null}
            </div>
          </div>
        );
      })}
    </div>
  );
}
