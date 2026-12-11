import type { ReactNode } from 'react';
import { Copy, Pencil, Plus } from 'lucide-react';
import type { Agent, NginxTarget } from '@/lib/api';
import { agentHasRole } from '@/lib/agent-role';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Input, Select, Textarea } from '@/components/ui/input';
import { Spinner, Switch } from '@/components/ui/primitives';

export type NginxTargetForm = {
  name: string;
  agentId: number;
  confPath: string;
  enabled: boolean;
  remark: string;
};

export const emptyNginxTargetForm: NginxTargetForm = {
  name: '',
  agentId: 0,
  confPath: '',
  enabled: true,
  remark: '',
};

export function NginxTargetDialog({
  open,
  editing,
  copySource,
  form,
  agents,
  saving,
  onOpenChange,
  onChange,
  onSave,
}: {
  open: boolean;
  editing: NginxTarget | null;
  copySource: NginxTarget | null;
  form: NginxTargetForm;
  agents: Agent[];
  saving: boolean;
  onOpenChange: (open: boolean) => void;
  onChange: <K extends keyof NginxTargetForm>(key: K, value: NginxTargetForm[K]) => void;
  onSave: () => void;
}) {
  const update = <K extends keyof NginxTargetForm>(key: K, value: NginxTargetForm[K]) =>
    onChange(key, value);
  const Icon = editing ? Pencil : copySource ? Copy : Plus;
  const title = editing ? '编辑 nginx 目标' : copySource ? '复制 nginx 目标' : '新增 nginx 目标';
  const nginxAgents = agents.filter(agent => agentHasRole(agent, 'nginx'));

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl">
        <div
          className="flex items-center gap-2 border-b px-6 py-4 pr-16"
          style={{ borderColor: 'var(--ns-border)' }}
        >
          <Icon size={18} className="text-[var(--ns-accent-strong)]" aria-hidden="true" />
          <DialogTitle>{title}</DialogTitle>
        </div>
        <div className="flex-1 space-y-4 overflow-y-auto px-6 py-5">
          <FormRow label="名称" required>
            <Input
              value={form.name}
              onChange={event => update('name', event.target.value)}
              placeholder="如：Nginx 目标"
            />
          </FormRow>
          <FormRow label="Agent" required>
            <Select
              value={form.agentId || ''}
              placeholder=""
              onChange={event => update('agentId', Number(event.target.value))}
            >
              {nginxAgents.length ? (
                nginxAgents.map(agent => (
                  <option key={agent.id} value={agent.id}>
                    {agent.hostname} · {agent.ip} · {agent.online ? '在线' : '离线'}
                  </option>
                ))
              ) : (
                <option value="__none__" disabled>
                  暂无可用于 nginx 的 Agent
                </option>
              )}
            </Select>
          </FormRow>
          <FormRow
            label="配置文件"
            required
            hint="一行一个绝对路径，支持通配符，如：/etc/nginx/conf.d/*.conf"
          >
            <Textarea
              className="mono min-h-28"
              value={form.confPath}
              onChange={event => update('confPath', event.target.value)}
              placeholder={'/etc/nginx/conf.d/*.conf\n/etc/nginx/nginx.conf'}
            />
          </FormRow>
          <FormRow label="启用">
            <div className="flex h-10 items-center gap-3">
              <Switch
                checked={form.enabled}
                onChange={value => update('enabled', value)}
                label="启用目标"
              />
              <span className="text-sm text-[var(--ns-text-muted)]">
                {form.enabled ? '启用' : '停用'}
              </span>
            </div>
          </FormRow>
          <FormRow label="备注">
            <Textarea
              value={form.remark}
              onChange={event => update('remark', event.target.value)}
              placeholder="可选"
            />
          </FormRow>
        </div>
        <div
          className="flex justify-end gap-2 border-t px-6 py-4"
          style={{ borderColor: 'var(--ns-border)' }}
        >
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={onSave} disabled={saving}>
            {saving ? <Spinner /> : null}
            保存
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function FormRow({
  label,
  required = false,
  hint,
  children,
}: {
  label: string;
  required?: boolean;
  hint?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="grid gap-2 sm:grid-cols-[96px_1fr] sm:items-start sm:gap-4">
      <div className="text-sm leading-5 text-[var(--ns-text-muted)] sm:pt-2.5 sm:text-right">
        {required ? <span className="mr-1 text-[var(--ns-danger)]">*</span> : null}
        {label}
      </div>
      <div className="min-w-0">
        {children}
        {hint ? (
          <p className="mt-1.5 text-xs leading-5 text-[var(--ns-text-muted)]">{hint}</p>
        ) : null}
      </div>
    </div>
  );
}
