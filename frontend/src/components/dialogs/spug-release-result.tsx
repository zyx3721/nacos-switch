import { ExternalLink } from 'lucide-react';
import type { SpugCreateResult, SpugReleaseMonitor } from '@/lib/api';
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
              <Badge tone={statusTone(link.status)}>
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
                  nginx：{restoreStatusLabel(monitor.restoreStatus)}
                </Badge>
                {monitor.attempts > 0 ? <span>已轮询 {monitor.attempts} 次</span> : null}
                {monitor.lastError ? (
                  <span
                    className="max-w-full truncate text-[var(--ns-danger)]"
                    title={monitor.lastError}
                  >
                    {monitor.lastError}
                  </span>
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

function monitorStatusLabel(status: string): string {
  switch (status) {
    case 'monitoring':
      return '监控中';
    case 'success':
      return '成功';
    case 'failed':
      return '失败';
    case 'unknown':
      return '结果未知';
    default:
      return status;
  }
}

function monitorTone(status: string): 'green' | 'red' | 'yellow' | 'blue' | 'slate' {
  if (status === 'success') return 'green';
  if (status === 'failed') return 'red';
  if (status === 'unknown') return 'yellow';
  if (status === 'monitoring') return 'blue';
  return 'slate';
}

function restoreStatusLabel(status: string): string {
  switch (status) {
    case 'pending':
      return '待恢复';
    case 'restored':
      return '已恢复';
    case 'failed':
      return '恢复失败';
    case 'skipped':
      return '保持注释';
    default:
      return status;
  }
}

function restoreTone(status: string): 'green' | 'red' | 'yellow' | 'blue' | 'slate' {
  if (status === 'restored') return 'green';
  if (status === 'failed') return 'red';
  if (status === 'pending') return 'blue';
  return 'slate';
}

function statusTone(status: string): 'green' | 'red' | 'yellow' | 'blue' | 'purple' | 'slate' {
  if (status === '3') return 'green';
  if (status === '-3' || status === '-1') return 'red';
  if (status === '2') return 'blue';
  if (status === '0' || status === '1') return 'yellow';
  return 'slate';
}
