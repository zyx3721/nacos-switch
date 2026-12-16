import { cn } from '@/lib/utils';
import { Badge } from '@/components/ui/primitives';

export function OperationStatusBadge({ status }: { status: string }) {
  const map: Record<
    string,
    { label: string; tone: 'green' | 'red' | 'yellow' | 'blue' | 'slate' }
  > = {
    running: { label: '执行中', tone: 'blue' },
    success: { label: '成功', tone: 'green' },
    partial: { label: '部分失败', tone: 'yellow' },
    failed: { label: '失败', tone: 'red' },
  };
  const item = map[status] ?? { label: status || '-', tone: 'slate' as const };
  return <Badge tone={item.tone}>{item.label}</Badge>;
}

export function ResultBadge({ result }: { result: string }) {
  const map: Record<string, { label: string; tone: 'green' | 'red' | 'yellow' | 'slate' }> = {
    success: { label: '成功', tone: 'green' },
    failed: { label: '失败', tone: 'red' },
    skipped: { label: '跳过', tone: 'yellow' },
  };
  const item = map[result] ?? { label: result || '-', tone: 'slate' as const };
  return <Badge tone={item.tone}>{item.label}</Badge>;
}

export function NginxResultBadge({
  result,
  shape = 'pill',
}: {
  result: string;
  shape?: 'pill' | 'rect';
}) {
  const map: Record<
    string,
    { label: string; tone: 'green' | 'red' | 'yellow' | 'blue' | 'slate' | 'purple' }
  > = {
    '': { label: '未启用', tone: 'slate' },
    disabled: { label: '已注释', tone: 'blue' },
    restored: { label: '已恢复', tone: 'green' },
    skipped: { label: '跳过', tone: 'purple' },
    blocked: { label: '未恢复', tone: 'yellow' },
    not_found: { label: '未命中', tone: 'yellow' },
    partial: { label: '部分成功', tone: 'yellow' },
    rolled_back: { label: '已回滚', tone: 'slate' },
    rollback_failed: { label: '回滚失败', tone: 'red' },
    failed: { label: '失败', tone: 'red' },
  };
  const item = map[result] ?? { label: result || '未启用', tone: 'slate' as const };
  return (
    <Badge
      tone={item.tone}
      className={cn(
        shape === 'rect' ? 'ns-badge-rect' : undefined,
        'shrink-0 whitespace-nowrap'
      )}
    >
      {item.label}
    </Badge>
  );
}

export function VerifyResultBadge({
  result,
  shape = 'pill',
}: {
  result: string;
  shape?: 'pill' | 'rect';
}) {
  const map: Record<string, { label: string; tone: 'green' | 'red' | 'yellow' | 'slate' }> = {
    '': { label: '待检查', tone: 'slate' },
    confirmed: { label: '已确认', tone: 'green' },
    silent_pending: { label: '观察中', tone: 'yellow' },
    insufficient_silence: { label: '静默不足', tone: 'red' },
    still_writing: { label: '仍有写入', tone: 'red' },
    no_write: { label: '无新写入', tone: 'red' },
    missing: { label: '日志未找到', tone: 'yellow' },
    no_agent: { label: '未找到 Agent', tone: 'yellow' },
    error: { label: '检查失败', tone: 'yellow' },
    skipped: { label: '已跳过', tone: 'slate' },
    still_online: { label: '仍在线', tone: 'red' },
    still_offline: { label: '仍离线', tone: 'red' },
  };
  const item = map[result] ?? { label: result || '待检查', tone: 'slate' as const };
  return (
    <Badge
      tone={item.tone}
      className={cn(shape === 'rect' ? 'ns-badge-rect' : undefined, 'whitespace-nowrap')}
    >
      {item.label}
    </Badge>
  );
}

export function AgentStatusBadge({ status }: { status: string }) {
  return (
    <Badge tone={status === 'online' ? 'green' : 'slate'}>
      {status === 'online' ? '在线' : '离线'}
    </Badge>
  );
}

export function EnabledTag({ enabled }: { enabled: boolean }) {
  return (
    <span
      className={cn('ns-status-tag', enabled ? 'ns-status-tag-enabled' : 'ns-status-tag-disabled')}
    >
      {enabled ? '启用' : '停用'}
    </span>
  );
}

export function BindingTag({ bound }: { bound: boolean }) {
  return (
    <span className={cn('ns-status-tag', bound ? 'ns-status-tag-bound' : 'ns-status-tag-unbound')}>
      {bound ? '已绑定' : '未绑定'}
    </span>
  );
}
