import { memo, type ReactNode } from 'react';
import type { SpugServicePreview } from '@/lib/api';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { Badge } from '@/components/ui/primitives';

export const ServiceCard = memo(function ServiceCard({
  service,
}: {
  service: SpugServicePreview;
}) {
  const matched = service.hosts.filter(host => host.status === 'matched').length;
  return (
    <div className="overflow-hidden rounded-xl border border-[var(--ns-border)]">
      <div className="flex flex-wrap items-center gap-2 border-b border-[var(--ns-border)] bg-[var(--ns-surface-soft)] px-4 py-2.5">
        <span className="text-sm font-medium text-[var(--ns-text)]">{service.serviceName}</span>
        <Badge tone="blue">{service.deployName}</Badge>
        {service.versionRequired ? <Badge tone="yellow">常规发布</Badge> : null}
        {service.isAudit ? <Badge tone="purple">需审核</Badge> : null}
        <span className="ml-auto text-xs text-[var(--ns-text-muted)]">
          主机 {matched}/{service.hosts.length} 台已匹配
        </span>
      </div>
      <div className="grid grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)_80px_minmax(0,1.2fr)] gap-3 border-b border-[var(--ns-border)] bg-[var(--ns-table-head-bg)] px-4 py-2 text-center text-xs font-semibold text-[var(--ns-text-muted)] backdrop-blur">
        <span>实例</span>
        <span>Spug 主机</span>
        <span>状态</span>
        <span>说明</span>
      </div>
      <div className="divide-y divide-[var(--ns-border)]">
        {service.hosts.map(host => (
          <div
            key={host.instance}
            className="grid grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)_80px_minmax(0,1.2fr)] items-center gap-3 px-4 py-2 text-center text-xs"
          >
            <span className="truncate text-[var(--ns-text)]">{host.instance}</span>
            <span className="truncate text-[var(--ns-text)]">{host.hostName || '-'}</span>
            <Badge tone={hostTone(host.status)} className="justify-self-center">
              {hostStatusLabel(host.status)}
            </Badge>
            <AppTooltip label={host.message || '-'} maxWidth={280} className="min-w-0">
              <span className="block cursor-help truncate text-[var(--ns-text-muted)]">
                {host.message || '-'}
              </span>
            </AppTooltip>
          </div>
        ))}
      </div>
    </div>
  );
});

export function Field({
  label,
  required = false,
  children,
}: {
  label: string;
  required?: boolean;
  children: ReactNode;
}) {
  return (
    <div className="min-w-0">
      <div className="mb-1 text-xs text-[var(--ns-text-muted)]">
        {required ? <span className="mr-1 text-[var(--ns-danger)]">*</span> : null}
        {label}
      </div>
      {children}
    </div>
  );
}

function hostStatusLabel(status: string): string {
  switch (status) {
    case 'matched':
      return '匹配';
    case 'conflict':
      return '冲突';
    case 'outside_pool':
      return '不在主机池';
    default:
      return '未匹配';
  }
}

function hostTone(status: string): 'green' | 'red' | 'yellow' | 'slate' {
  if (status === 'matched') return 'green';
  if (status === 'outside_pool') return 'yellow';
  if (status === 'conflict' || status === 'not_found') return 'red';
  return 'slate';
}
