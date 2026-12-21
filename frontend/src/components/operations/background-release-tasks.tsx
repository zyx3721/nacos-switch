import { type CSSProperties } from 'react';
import { ChevronRight } from 'lucide-react';
import type { SpugReleaseMonitor } from '@/lib/api';
import {
  isReleaseMonitorActive,
  monitorStatusLabel,
  monitorTone,
  restoreStatusLabel,
  restoreTone,
} from '@/lib/spug';
import { formatTime } from '@/lib/utils';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { SpugLogo } from '@/components/SpugLogo';
import { Badge, EmptyState } from '@/components/ui/primitives';

export function BackgroundReleaseTasks({
  items,
  onOpen,
}: {
  items: SpugReleaseMonitor[];
  onOpen: (requestId: number) => void;
}) {
  if (!items.length) {
    return (
      <EmptyState
        title="暂无发布联动任务"
        description="创建并自动执行 Spug 发布后，可在这里继续查看发布状态与日志"
      />
    );
  }
  const ordered = [...items].sort((left, right) => {
    const leftActive = isReleaseMonitorActive(left) ? 0 : 1;
    const rightActive = isReleaseMonitorActive(right) ? 0 : 1;
    if (leftActive !== rightActive) return leftActive - rightActive;
    return leftActive === 0 ? left.id - right.id : right.id - left.id;
  });
  return (
    <div className="space-y-2.5">
      {ordered.map(item => (
        <ReleaseTaskCard key={item.id} item={item} onOpen={() => onOpen(item.requestId)} />
      ))}
    </div>
  );
}

function ReleaseTaskCard({ item, onOpen }: { item: SpugReleaseMonitor; onOpen: () => void }) {
  const services = item.serviceNames?.length ? item.serviceNames.join('、') : '未记录服务';
  return (
    <button
      type="button"
      onClick={onOpen}
      className="ns-task-card group w-full cursor-pointer rounded-xl p-3 text-left"
      style={{ '--ns-task-accent': '#8b5cf6' } as CSSProperties}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <SpugLogo size={16} className="shrink-0 text-[var(--ns-accent-strong)]" />
          <span className="truncate text-sm font-semibold text-[var(--ns-text)]">
            {item.envName || `环境 #${item.envId}`}
          </span>
          <Badge tone={monitorTone(item.releaseStatus)}>
            {monitorStatusLabel(item.releaseStatus)}
          </Badge>
        </div>
        <span className="mono shrink-0 text-[11px] text-[var(--ns-text-muted)]">
          #{item.requestId}
        </span>
      </div>

      <div className="mt-2 flex flex-wrap items-center gap-2 text-[11px]">
        <span className="min-w-0 truncate text-[var(--ns-text-muted)]">{services}</span>
        <Badge tone={restoreTone(item.restoreStatus)}>
          nginx：{restoreStatusLabel(item.restoreStatus, item.releaseStatus)}
        </Badge>
      </div>

      <div className="mt-2.5 flex items-center justify-between gap-2 text-[11px] text-[var(--ns-text-muted)]">
        <span>
          实例 {item.addresses?.length ?? 0} 个 · 已轮询 {item.attempts} 次
        </span>
        <span className="flex shrink-0 items-center gap-1">
          更新于 {formatTime(item.updatedAt)}
          <ChevronRight className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5" />
        </span>
      </div>

      {item.lastError ? (
        <AppTooltip
          label={item.lastError}
          wrap
          placement="top"
          maxWidth={480}
          maxHeight={240}
          className="block"
        >
          <span className="mt-2 block cursor-help truncate rounded-md bg-red-500/10 px-2 py-1 text-[11px] text-[var(--ns-danger)]">
            {item.lastError}
          </span>
        </AppTooltip>
      ) : null}
    </button>
  );
}
