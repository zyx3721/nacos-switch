import type { ReactNode } from 'react';
import { Copy, Layers, Link2, Pencil, Plus, Trash2 } from 'lucide-react';
import type { BatchBundle, BatchPlan, Environment, NginxTarget, SpugBinding } from '@/lib/api';
import { SpugLogo } from '@/components/SpugLogo';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Input, Select } from '@/components/ui/input';
import { MultiSelect } from '@/components/ui/multi-select';
import { Spinner, Switch } from '@/components/ui/primitives';

export type EnvironmentForm = {
  name: string;
  version: string;
  serverUrl: string;
  namespace: string;
  group: string;
  cluster: string;
  username: string;
  password: string;
  accessToken: string;
  parallel: number;
  offlineVerifyBufferSec: number;
  offlineVerifyIntervalSec: number;
  offlineVerifyMaxAttempts: number;
  offlineVerifyMultiplier: number;
  onlineVerifyIntervalSec: number;
  onlineVerifyMaxAttempts: number;
  nginxTargetIds: number[];
  batchPlan: BatchPlan;
  batchBundles: BatchBundle[];
  spugBindings: SpugBinding[];
  spugHostAliases: Record<string, string>;
  spugRequireOffline: boolean;
  spugPollIntervalSec: number;
  spugPollMaxMinutes: number;
  enabled: boolean;
  remark: string;
};

export const emptyEnvironmentForm: EnvironmentForm = {
  name: '',
  version: '1.x',
  serverUrl: 'http://127.0.0.1:8848',
  namespace: 'public',
  group: 'DEFAULT_GROUP',
  cluster: 'DEFAULT',
  username: '',
  password: '',
  accessToken: '',
  parallel: 8,
  offlineVerifyBufferSec: 10,
  offlineVerifyIntervalSec: 5,
  offlineVerifyMaxAttempts: 4,
  offlineVerifyMultiplier: 3,
  onlineVerifyIntervalSec: 5,
  onlineVerifyMaxAttempts: 4,
  nginxTargetIds: [],
  batchPlan: {},
  batchBundles: [],
  spugBindings: [],
  spugHostAliases: {},
  spugRequireOffline: true,
  spugPollIntervalSec: 3,
  spugPollMaxMinutes: 30,
  enabled: true,
  remark: '',
};

export function EnvironmentDialog({
  open,
  editing,
  copySource,
  form,
  targets,
  saving,
  testing,
  batchPlanCount,
  batchBundleCount,
  spugDeployCount,
  spugEnabled,
  spugTesting,
  onOpenChange,
  onChange,
  onOpenBatchPlan,
  onClearBatchPlan,
  onOpenBatchBundles,
  onClearBatchBundles,
  onOpenSpugBinding,
  onClearSpugBinding,
  onSave,
}: {
  open: boolean;
  editing: Environment | null;
  copySource: Environment | null;
  form: EnvironmentForm;
  targets: NginxTarget[];
  saving: boolean;
  testing: boolean;
  batchPlanCount: number;
  batchBundleCount: number;
  spugDeployCount: number;
  spugEnabled: boolean;
  spugTesting: boolean;
  onOpenChange: (open: boolean) => void;
  onChange: <K extends keyof EnvironmentForm>(key: K, value: EnvironmentForm[K]) => void;
  onOpenBatchPlan: () => void;
  onClearBatchPlan: () => void;
  onOpenBatchBundles: () => void;
  onClearBatchBundles: () => void;
  onOpenSpugBinding: () => void;
  onClearSpugBinding: () => void;
  onSave: () => void;
}) {
  const update = <K extends keyof EnvironmentForm>(key: K, value: EnvironmentForm[K]) =>
    onChange(key, value);
  const Icon = editing ? Pencil : copySource ? Copy : Plus;
  const title = editing ? '编辑环境' : copySource ? '复制环境' : '添加环境';
  const credentialHint = copySource
    ? '留空沿用原环境凭据；填写则覆盖副本凭据'
    : editing
      ? '留空表示保持不变'
      : undefined;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[920px]">
        <div className="flex items-center gap-2 border-b border-[var(--ns-border)] px-6 py-4 pr-16">
          <Icon size={18} className="text-[var(--ns-accent-strong)]" aria-hidden="true" />
          <DialogTitle className="text-base font-semibold">{title}</DialogTitle>
        </div>
        <div className="flex-1 space-y-4 overflow-y-auto px-6 py-5">
          <FormRow label="名称" required>
            <Input
              value={form.name}
              onChange={event => update('name', event.target.value)}
              placeholder="如：生产环境"
            />
          </FormRow>
          <FormRow label="Nacos 版本" required>
            <Select value={form.version} onChange={event => update('version', event.target.value)}>
              <option value="1.x">1.x</option>
              <option value="2.x">2.x</option>
              <option value="3.x">3.x</option>
            </Select>
          </FormRow>
          <FormRow label="服务地址" required>
            <Input
              value={form.serverUrl}
              onChange={event => update('serverUrl', event.target.value)}
              placeholder="http://127.0.0.1:8848"
            />
          </FormRow>
          <FormRow label="命名空间">
            <Input
              value={form.namespace}
              onChange={event => update('namespace', event.target.value)}
            />
          </FormRow>
          <FormRow label="分组">
            <Input value={form.group} onChange={event => update('group', event.target.value)} />
          </FormRow>
          <FormRow label="集群">
            <Input value={form.cluster} onChange={event => update('cluster', event.target.value)} />
          </FormRow>
          <FormRow label="并发数" hint="批量操作时同时处理的实例数量，范围为：1-64">
            <Input
              type="number"
              min={1}
              max={64}
              value={form.parallel}
              onChange={event => update('parallel', Number(event.target.value))}
              onBlur={() => {
                const value = Number.isFinite(form.parallel) ? Math.trunc(form.parallel) : 1;
                update('parallel', Math.min(64, Math.max(1, value)));
              }}
            />
          </FormRow>
          <FormRow label="下线配置">
            <div className="grid gap-3 sm:grid-cols-2">
              <CompactField
                label="下线缓冲秒数"
                hint="下线动作完成后等待该时长再开始检查，范围为：0-600"
              >
                <Input
                  type="number"
                  min={0}
                  max={600}
                  value={form.offlineVerifyBufferSec}
                  onChange={event => update('offlineVerifyBufferSec', Number(event.target.value))}
                  onBlur={() =>
                    update(
                      'offlineVerifyBufferSec',
                      clampNumber(form.offlineVerifyBufferSec, 0, 600, 10)
                    )
                  }
                />
              </CompactField>
              <CompactField label="每轮等待秒数" hint="每轮日志检查前等待的秒数，范围为：1-60">
                <Input
                  type="number"
                  min={1}
                  max={60}
                  value={form.offlineVerifyIntervalSec}
                  onChange={event => update('offlineVerifyIntervalSec', Number(event.target.value))}
                  onBlur={() =>
                    update(
                      'offlineVerifyIntervalSec',
                      clampNumber(form.offlineVerifyIntervalSec, 1, 60, 5)
                    )
                  }
                />
              </CompactField>
              <CompactField label="最大检查轮数" hint="连续静默所需轮数，范围为：1-20">
                <Input
                  type="number"
                  min={1}
                  max={20}
                  value={form.offlineVerifyMaxAttempts}
                  onChange={event => update('offlineVerifyMaxAttempts', Number(event.target.value))}
                  onBlur={() =>
                    update(
                      'offlineVerifyMaxAttempts',
                      clampNumber(form.offlineVerifyMaxAttempts, 1, 20, 4)
                    )
                  }
                />
              </CompactField>
              <CompactField label="总轮数倍数" hint="总检查轮数 = 最大轮数 × 倍数，倍数至少为 2">
                <Input
                  type="number"
                  min={2}
                  value={form.offlineVerifyMultiplier}
                  onChange={event => update('offlineVerifyMultiplier', Number(event.target.value))}
                  onBlur={() => {
                    const value = Number.isFinite(form.offlineVerifyMultiplier)
                      ? Math.trunc(form.offlineVerifyMultiplier)
                      : 3;
                    update('offlineVerifyMultiplier', Math.max(2, value));
                  }}
                />
              </CompactField>
            </div>
          </FormRow>
          <FormRow label="上线配置">
            <div className="grid gap-3 sm:grid-cols-2">
              <CompactField label="每轮等待秒数" hint="每轮日志检查前等待的秒数，范围为：1-60">
                <Input
                  type="number"
                  min={1}
                  max={60}
                  value={form.onlineVerifyIntervalSec}
                  onChange={event => update('onlineVerifyIntervalSec', Number(event.target.value))}
                  onBlur={() =>
                    update(
                      'onlineVerifyIntervalSec',
                      clampNumber(form.onlineVerifyIntervalSec, 1, 60, 5)
                    )
                  }
                />
              </CompactField>
              <CompactField label="最大检查轮数" hint="最多检查的轮数，范围为：1-20">
                <Input
                  type="number"
                  min={1}
                  max={20}
                  value={form.onlineVerifyMaxAttempts}
                  onChange={event => update('onlineVerifyMaxAttempts', Number(event.target.value))}
                  onBlur={() =>
                    update(
                      'onlineVerifyMaxAttempts',
                      clampNumber(form.onlineVerifyMaxAttempts, 1, 20, 4)
                    )
                  }
                />
              </CompactField>
            </div>
          </FormRow>
          <FormRow label="用户名">
            <Input
              value={form.username}
              onChange={event => update('username', event.target.value)}
              placeholder="开启鉴权时填写"
            />
          </FormRow>
          <FormRow label="密码" hint={credentialHint}>
            <Input
              type="password"
              value={form.password}
              onChange={event => update('password', event.target.value)}
              placeholder={
                copySource
                  ? copySource.hasPassword
                    ? '留空沿用原环境凭据'
                    : '可留空'
                  : editing?.hasPassword
                    ? '已设置，留空保持不变'
                    : '可留空'
              }
            />
          </FormRow>
          <FormRow label="AccessToken" hint={credentialHint}>
            <Input
              type="password"
              value={form.accessToken}
              onChange={event => update('accessToken', event.target.value)}
              placeholder={
                copySource
                  ? copySource.hasToken
                    ? '留空沿用原环境凭据'
                    : '可留空，自动登录获取'
                  : editing?.hasToken
                    ? '已设置，留空保持不变'
                    : '可留空，自动登录获取'
              }
            />
          </FormRow>
          <FormRow label="实例分批计划">
            <div className="flex flex-wrap items-center gap-3">
              <span className="text-sm text-[var(--ns-text-muted)]">
                {batchPlanCount > 0 ? `已配置 ${batchPlanCount} 个服务` : '未配置'}
              </span>
              <Button
                size="sm"
                onClick={onOpenBatchPlan}
                disabled={!form.serverUrl.trim() || saving || testing || spugTesting}
              >
                {testing ? <Spinner /> : <Layers />}
                配置分批
              </Button>
              {batchPlanCount > 0 ? (
                <Button
                  variant="outline"
                  size="sm"
                  className="ns-btn-danger"
                  onClick={onClearBatchPlan}
                  disabled={saving || testing}
                >
                  <Trash2 /> 清除分批
                </Button>
              ) : null}
              <span className="text-xs text-[var(--ns-text-muted)]">
                {form.serverUrl.trim()
                  ? '可选：为多实例服务固定分组，配置后点击实例自动选中同组'
                  : '配置服务地址后可配置分批'}
              </span>
            </div>
          </FormRow>
          {batchPlanCount > 0 ? (
            <FormRow label="分批联动组">
              <div className="flex flex-wrap items-center gap-3">
                <span className="text-sm text-[var(--ns-text-muted)]">
                  {batchBundleCount > 0 ? `已配置 ${batchBundleCount} 个联动组` : '未配置'}
                </span>
                <Button
                  size="sm"
                  onClick={onOpenBatchBundles}
                  disabled={saving || testing || spugTesting}
                >
                  <Link2 /> 配置联动组
                </Button>
                {batchBundleCount > 0 ? (
                  <Button
                    variant="outline"
                    size="sm"
                    className="ns-btn-danger"
                    onClick={onClearBatchBundles}
                    disabled={saving}
                  >
                    <Trash2 /> 清除联动组
                  </Button>
                ) : null}
                <span className="text-xs text-[var(--ns-text-muted)]">
                  将已配置分批的服务捆绑为组，实例页勾选时联动选中同组当前批次
                </span>
              </div>
            </FormRow>
          ) : null}
          <FormRow label="Spug 发布联动">
            <div className="flex flex-wrap items-center gap-3">
              <span className="text-sm text-[var(--ns-text-muted)]">
                {spugDeployCount > 0 ? `已绑定 ${spugDeployCount} 个服务` : '未配置'}
              </span>
              <Button
                size="sm"
                onClick={onOpenSpugBinding}
                disabled={!spugEnabled || saving || spugTesting || testing}
              >
                {spugTesting ? <Spinner /> : <SpugLogo size={16} />}
                配置联动
              </Button>
              {spugDeployCount > 0 ? (
                <Button
                  variant="outline"
                  size="sm"
                  className="ns-btn-danger"
                  onClick={onClearSpugBinding}
                  disabled={saving}
                >
                  <Trash2 /> 清除绑定
                </Button>
              ) : null}
              <span className="text-xs text-[var(--ns-text-muted)]">
                {spugEnabled
                  ? '选择 Spug 应用并为服务绑定发布配置，实例页可按批次创建发布申请'
                  : '启用 Spug 后可配置联动'}
              </span>
            </div>
          </FormRow>
          {spugDeployCount > 0 ? (
            <>
              <FormRow label="发布联动校验">
                <div className="flex flex-wrap items-center gap-3 pt-1.5">
                  <Switch
                    checked={form.spugRequireOffline}
                    onChange={value => update('spugRequireOffline', value)}
                    label="服务实例下线后才能执行"
                  />
                  <span className="text-xs text-[var(--ns-text-muted)]">
                    开启后，所选实例必须全部离线才能打开发布联动；关闭后允许在线实例创建发布申请
                  </span>
                </div>
              </FormRow>
              <FormRow
                label="发布监控"
                hint="自动执行后按此频率查询 Spug 发布状态与日志；发布成功后继续轮询 Nacos，等待本批实例全部上线后再恢复 nginx。Spug 成功后至少保留 5 分钟等待窗口。"
              >
                <div className="flex flex-wrap items-center gap-3">
                  <label className="flex items-center gap-2 text-xs text-[var(--ns-text-muted)]">
                    轮询间隔
                    <span className="w-24">
                      <Input
                        type="number"
                        min={1}
                        max={60}
                        value={form.spugPollIntervalSec}
                        onChange={event =>
                          update('spugPollIntervalSec', Number(event.target.value) || 1)
                        }
                      />
                    </span>
                    秒
                  </label>
                  <label className="flex items-center gap-2 text-xs text-[var(--ns-text-muted)]">
                    最长等待
                    <span className="w-24">
                      <Input
                        type="number"
                        min={1}
                        max={1440}
                        value={form.spugPollMaxMinutes}
                        onChange={event =>
                          update('spugPollMaxMinutes', Number(event.target.value) || 1)
                        }
                      />
                    </span>
                    分钟
                  </label>
                </div>
              </FormRow>
            </>
          ) : null}
          <FormRow
            label="nginx 目标"
            hint="批量上下线时默认联动的 nginx 目标，可多选；执行时可更换"
          >
            <MultiSelect
              options={targets.map(target => ({
                value: target.id,
                label: `${target.name} · ${target.agentName || '未知 Agent'} · ${target.agentStatus === 'online' ? '在线' : '离线'}${target.enabled ? '' : '（已停用）'}`,
              }))}
              values={form.nginxTargetIds}
              onChange={values => update('nginxTargetIds', values)}
              emptyLabel="不绑定 nginx 目标"
            />
          </FormRow>
          <FormRow label="备注">
            <Input
              value={form.remark}
              onChange={event => update('remark', event.target.value)}
              placeholder="可选"
            />
          </FormRow>
          <FormRow label="启用">
            <div className="flex items-center gap-3 pt-1.5">
              <Switch
                checked={form.enabled}
                onChange={value => update('enabled', value)}
                label="启用环境"
              />
            </div>
          </FormRow>
        </div>
        <div className="flex justify-end gap-2 border-t border-[var(--ns-border)] px-6 py-4">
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
    <div className="grid gap-2 sm:grid-cols-[128px_1fr] sm:items-start sm:gap-4">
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

function CompactField({
  label,
  hint,
  children,
}: {
  label: string;
  hint: string;
  children: ReactNode;
}) {
  return (
    <div className="min-w-0">
      <div className="mb-1 text-xs text-[var(--ns-text-muted)]">{label}</div>
      {children}
      <p className="mt-1.5 whitespace-nowrap text-xs leading-5 text-[var(--ns-text-muted)]">
        {hint}
      </p>
    </div>
  );
}

function clampNumber(value: number, min: number, max: number, fallback: number) {
  const next = Number.isFinite(value) ? Math.trunc(value) : fallback;
  return Math.min(max, Math.max(min, next));
}
