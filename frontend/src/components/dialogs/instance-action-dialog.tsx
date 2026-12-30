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
import { Field, Textarea } from '@/components/ui/input';
import { MultiSelect } from '@/components/ui/multi-select';
import { Badge, Spinner } from '@/components/ui/primitives';

export function InstanceActionDialog({
  open,
  action,
  environmentName,
  instances,
  targets,
  nginxTargetIds,
  note,
  batchPlanSummary,
  pending,
  onOpenChange,
  onNginxTargetsChange,
  onNoteChange,
  onConfirm,
}: {
  open: boolean;
  action: 'online' | 'offline' | null;
  environmentName?: string;
  instances: Instance[];
  targets: NginxTarget[];
  nginxTargetIds: number[];
  note: string;
  batchPlanSummary: string[];
  pending: boolean;
  onOpenChange: (open: boolean) => void;
  onNginxTargetsChange: (value: number[]) => void;
  onNoteChange: (value: string) => void;
  onConfirm: () => void;
}) {
  const offline = action === 'offline';

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader className="shrink-0">
          <DialogTitle>{offline ? '批量下线' : '批量上线'}</DialogTitle>
          <DialogDescription>
            环境：{environmentName ?? '-'} · 已选 {instances.length} 个实例
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="ns-hidden-scrollbar flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto">
          <div
            className={`shrink-0 rounded-lg border px-3 py-2 text-xs ${
              offline
                ? 'border-amber-500/30 bg-amber-500/10 text-[var(--ns-warning)]'
                : 'border-blue-500/30 bg-blue-500/10 text-[var(--ns-info)]'
            }`}
          >
            {offline
              ? '下线将先注释 nginx 目标中对应地址，再调用 Nacos 下线；已处于下线状态的实例会跳过。若实例正被其他批次操作，本次会自动跳过该实例。'
              : '上线将先调用 Nacos 上线，再恢复 nginx 中该地址的注释；已处于上线状态的实例会跳过。若实例正被其他批次操作，本次会自动跳过该实例。'}
          </div>
          {batchPlanSummary.length > 0 ? (
            <div className="shrink-0 rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-3 py-2">
              <p className="text-xs font-semibold text-[var(--ns-text)]">分批计划</p>
              <div className="ns-scroll-visible mt-1 max-h-32 space-y-1 overflow-y-auto pr-1">
                {batchPlanSummary.map(line => (
                  <p key={line} className="text-xs text-[var(--ns-text-muted)]">
                    {line}
                  </p>
                ))}
              </div>
            </div>
          ) : null}
          <Field label="联动 nginx 目标" className="shrink-0">
            <MultiSelect
              options={targets.map(target => ({
                value: target.id,
                label: `${target.name} · ${target.agentName || '未知 Agent'} · ${target.agentStatus === 'online' ? '在线' : '离线'}${target.enabled ? '' : '（已停用）'}`,
              }))}
              values={nginxTargetIds}
              onChange={onNginxTargetsChange}
              emptyLabel="不联动 nginx"
            />
          </Field>
          <Field label="备注" className="shrink-0">
            <Textarea
              value={note}
              onChange={event => onNoteChange(event.target.value)}
              placeholder="可选，记录本次操作原因"
            />
          </Field>
          <div className="flex max-h-64 min-h-[140px] flex-1 shrink-0 flex-col overflow-hidden rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)]">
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
            <div className="ns-scroll-visible min-h-0 flex-1 space-y-1.5 overflow-y-auto p-2.5">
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
        <DialogFooter className="shrink-0">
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
