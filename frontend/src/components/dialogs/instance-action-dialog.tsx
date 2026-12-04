import { Check, Server } from 'lucide-react';
import type { Instance, NginxTarget } from '@/lib/api';
import { instanceKey } from '@/lib/utils';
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
import { Field, Select, Textarea } from '@/components/ui/input';
import { Badge, Spinner } from '@/components/ui/primitives';

export function InstanceActionDialog({
  open,
  action,
  environmentName,
  instances,
  targets,
  nginxTargetId,
  note,
  pending,
  onOpenChange,
  onNginxTargetChange,
  onNoteChange,
  onConfirm,
}: {
  open: boolean;
  action: 'online' | 'offline' | null;
  environmentName?: string;
  instances: Instance[];
  targets: NginxTarget[];
  nginxTargetId: number | null;
  note: string;
  pending: boolean;
  onOpenChange: (open: boolean) => void;
  onNginxTargetChange: (value: number | null) => void;
  onNoteChange: (value: string) => void;
  onConfirm: () => void;
}) {
  const offline = action === 'offline';

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{offline ? '批量下线' : '批量上线'}</DialogTitle>
          <DialogDescription>
            环境：{environmentName ?? '-'} · 已选 {instances.length} 个实例
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-4">
          <div
            className={
              offline
                ? 'rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-[var(--ns-warning)]'
                : 'rounded-lg border border-blue-500/30 bg-blue-500/10 px-3 py-2 text-xs text-[var(--ns-info)]'
            }
          >
            {offline
              ? '下线将先注释 nginx 目标中对应地址，再调用 Nacos 下线；已处于下线状态的实例会跳过。'
              : '上线将先调用 Nacos 上线，再恢复 nginx 中该地址的注释；已处于上线状态的实例会跳过。'}
          </div>
          <Field label="联动 nginx 目标">
            <Select
              value={nginxTargetId ?? ''}
              onChange={event =>
                onNginxTargetChange(event.target.value ? Number(event.target.value) : null)
              }
            >
              <option value="">不联动 nginx</option>
              {targets.length ? (
                targets.map(target => (
                  <option key={target.id} value={target.id}>
                    {target.name}（{target.agentName || '未知 Agent'} ·{' '}
                    {target.agentStatus === 'online' ? '在线' : '离线'}）
                  </option>
                ))
              ) : (
                <option value="__none__" disabled>
                  暂无 nginx 目标
                </option>
              )}
            </Select>
          </Field>
          <Field label="备注">
            <Textarea
              value={note}
              onChange={event => onNoteChange(event.target.value)}
              placeholder="可选，记录本次操作原因"
            />
          </Field>
          <div className="overflow-hidden rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)]">
            <div
              className="flex items-center justify-between gap-2 border-b px-3.5 py-2.5"
              style={{ borderColor: 'var(--ns-border)' }}
            >
              <span className="flex items-center gap-2 text-xs font-semibold text-[var(--ns-text)]">
                <span className="grid h-6 w-6 place-items-center rounded-md bg-[var(--ns-accent-soft)] text-[var(--ns-accent-strong)]">
                  <Server className="h-3.5 w-3.5" aria-hidden="true" />
                </span>
                待操作实例
              </span>
              <Badge tone="blue">{instances.length} 个</Badge>
            </div>
            <div className="ns-scroll-visible max-h-48 space-y-1.5 overflow-y-auto p-2.5">
              {instances.map(instance => (
                <div
                  key={instanceKey(instance)}
                  className="ns-instance-row flex items-center justify-between gap-3 rounded-lg px-3 py-2"
                >
                  <div className="min-w-0">
                    <p className="truncate text-xs font-medium text-[var(--ns-text)]">
                      {instance.serviceName}
                    </p>
                    <p className="mono mt-0.5 truncate text-[11px] text-[var(--ns-text-muted)]">
                      {instance.ip}:{instance.port}
                    </p>
                  </div>
                  <Badge tone={instance.enabled ? 'green' : 'slate'} dot>
                    {instance.enabled ? '在线' : '离线'}
                  </Badge>
                </div>
              ))}
            </div>
          </div>
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button variant={offline ? 'danger' : 'success'} onClick={onConfirm} disabled={pending}>
            {pending ? <Spinner /> : <Check />}
            确认{offline ? '下线' : '上线'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
