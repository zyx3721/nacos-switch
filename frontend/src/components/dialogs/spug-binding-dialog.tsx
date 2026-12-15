import { useEffect, useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link2, Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  type InstanceLoadResult,
  type SpugApp,
  type SpugDeploy,
  type SpugVersionInfo,
} from '@/lib/api';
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
import { Select } from '@/components/ui/input';
import { ServiceCombobox } from '@/components/ui/service-combobox';
import { Badge, ErrorBox, Spinner } from '@/components/ui/primitives';
import type { EnvironmentForm } from '@/components/dialogs/environment-dialog';

type Row = {
  key: number;
  serviceName: string;
  deployId: number;
};

export function SpugBindingDialog({
  open,
  environmentId,
  form,
  onOpenChange,
  onSave,
}: {
  open: boolean;
  environmentId: number | null;
  form: EnvironmentForm;
  onOpenChange: (open: boolean) => void;
  onSave: (binding: { spugAppId: number; spugDeployMap: Record<string, number> }) => void;
}) {
  const [appId, setAppId] = useState(0);
  const [rows, setRows] = useState<Row[]>([]);

  const apps = useQuery({
    queryKey: ['spug-apps'],
    queryFn: () => api.get<{ items: SpugApp[]; versionInfo: SpugVersionInfo }>('/api/spug/apps'),
    enabled: open,
    retry: false,
  });

  const deploys = useQuery({
    queryKey: ['spug-deploys', appId],
    queryFn: () => api.get<SpugDeploy[]>(`/api/spug/deploys?appId=${appId}`),
    enabled: open && appId > 0,
    retry: false,
  });

  const instances = useQuery({
    queryKey: ['spug-binding-instances', environmentId],
    queryFn: () =>
      api.get<InstanceLoadResult>(`/api/environments/${environmentId}/instances`),
    enabled: open && Boolean(environmentId),
    retry: false,
  });

  const serviceNames = useMemo(
    () =>
      Array.from(new Set((instances.data?.instances ?? []).map(item => item.serviceName))).sort(
        (left, right) => left.localeCompare(right, 'zh-CN')
      ),
    [instances.data]
  );

  useEffect(() => {
    if (!open) {
      setRows([]);
      return;
    }
    setAppId(form.spugAppId > 0 ? form.spugAppId : 0);
    setRows(
      Object.entries(form.spugDeployMap ?? {}).map(([serviceName, deployId], index) => ({
        key: index + 1,
        serviceName,
        deployId,
      }))
    );
  }, [open]);

  const updateRow = (key: number, patch: Partial<Row>) =>
    setRows(previous => previous.map(row => (row.key === key ? { ...row, ...patch } : row)));

  const addRow = () =>
    setRows(previous => [
      ...previous,
      { key: Date.now() + previous.length, serviceName: '', deployId: 0 },
    ]);

  const removeRow = (key: number) =>
    setRows(previous => previous.filter(row => row.key !== key));

  const save = () => {
    if (appId <= 0) {
      toast.error('请选择 Spug 应用');
      return;
    }
    const mapping: Record<string, number> = {};
    for (const row of rows) {
      const serviceName = row.serviceName.trim();
      if (!serviceName) {
        toast.error('服务名不能为空');
        return;
      }
      if (row.deployId <= 0) {
        toast.error(`服务 ${serviceName} 未选择发布配置`);
        return;
      }
      if (mapping[serviceName]) {
        toast.error(`服务 ${serviceName} 重复配置`);
        return;
      }
      mapping[serviceName] = row.deployId;
    }
    onSave({ spugAppId: appId, spugDeployMap: mapping });
    onOpenChange(false);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="h-[88vh] max-h-[900px] max-w-[960px]">
        <DialogHeader>
          <div className="flex items-center gap-2">
            <Link2 size={18} className="text-[var(--ns-accent-strong)]" aria-hidden="true" />
            <DialogTitle>Spug 发布联动</DialogTitle>
            {apps.data?.versionInfo.family ? (
              <Badge tone="blue">{apps.data.versionInfo.family}</Badge>
            ) : null}
          </div>
          <DialogDescription>
            为当前环境选择 Spug 应用，再按 Nacos 服务名绑定发布配置
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="flex min-h-0 flex-1 flex-col gap-4 overflow-hidden">
          {apps.error ? (
            <ErrorBox message={`读取 Spug 应用失败：${(apps.error as Error).message}`} />
          ) : null}
          <div className="grid shrink-0 gap-2 sm:grid-cols-[auto_1fr] sm:items-center sm:gap-4">
            <div className="text-sm text-[var(--ns-text-muted)]">Spug 应用</div>
            <Select
              value={appId > 0 ? appId : ''}
              placeholder={apps.isLoading ? '加载中' : '请选择应用'}
              emptyText="暂无 Spug 应用"
              viewportClassName="ns-select-scrollbar max-h-52 overflow-y-auto overscroll-contain"
              onChange={event => {
                setAppId(Number(event.target.value) || 0);
                setRows([]);
              }}
              disabled={apps.isLoading}
            >
              {(apps.data?.items ?? []).map(app => (
                <option key={app.id} value={app.id}>
                  {app.name}
                  {app.key ? ` · ${app.key}` : ''}
                </option>
              ))}
            </Select>
          </div>

          <p className="shrink-0 text-xs leading-5 text-[var(--ns-text-muted)]">
            发布配置位于 Spug「应用发布 → 发布配置」中应用下的环境行，例如 erp-ad 下的
            ERP-PRO、ERP-UAT
          </p>
          <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border border-[var(--ns-border)]">
            <div className="grid shrink-0 grid-cols-[minmax(0,1fr)_minmax(0,1fr)_40px] gap-3 border-b border-[var(--ns-border)] bg-[var(--ns-surface-soft)] px-3 py-2 text-xs text-[var(--ns-text-muted)]">
              <span>Nacos 服务名</span>
              <span>Spug 发布配置</span>
              <span />
            </div>
            {rows.length === 0 ? (
              <div className="flex flex-1 items-center justify-center px-3 py-6 text-center text-sm text-[var(--ns-text-muted)]">
                暂无绑定，点击下方添加
              </div>
            ) : (
              <div className="ns-hidden-scrollbar min-h-0 flex-1 divide-y divide-[var(--ns-border)] overflow-y-auto">
                {rows.map(row => (
                  <div
                    key={row.key}
                    className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_40px] items-center gap-3 px-3 py-2"
                  >
                    <ServiceCombobox
                      value={row.serviceName}
                      onChange={value => updateRow(row.key, { serviceName: value })}
                      options={serviceNames}
                      placeholder="如 ad-server"
                      ariaLabel="Nacos 服务名"
                    />
                    <Select
                      value={row.deployId > 0 ? row.deployId : ''}
                      placeholder={deploys.isLoading ? '加载中' : '请选择发布配置'}
                      emptyText="暂无发布配置"
                      viewportClassName="ns-select-scrollbar max-h-52 overflow-y-auto overscroll-contain"
                      onChange={event =>
                        updateRow(row.key, { deployId: Number(event.target.value) || 0 })
                      }
                      disabled={appId <= 0 || deploys.isLoading}
                    >
                      {(deploys.data ?? []).map(deploy => (
                        <option
                          key={deploy.id}
                          value={deploy.id}
                          title={`配置 #${deploy.id}`}
                        >
                          {deploy.app_name || `应用 #${deploy.app}`} ·{' '}
                          {deploy.env_name || `配置 #${deploy.id}`}
                          {deploy.is_audit ? ' · 需审核' : ''}
                        </option>
                      ))}
                    </Select>
                    <Button
                      variant="outline"
                      size="icon"
                      className="ns-btn-danger"
                      aria-label={`删除 ${row.serviceName || '服务'}`}
                      onClick={() => removeRow(row.key)}
                    >
                      <Trash2 />
                    </Button>
                  </div>
                ))}
              </div>
            )}
          </div>
          <div className="flex shrink-0 flex-wrap items-center gap-3">
            <Button
              variant="outline"
              className="ns-btn-accent-outline"
              size="sm"
              onClick={addRow}
              disabled={appId <= 0}
            >
              <Plus /> 添加服务
            </Button>
            {deploys.error ? (
              <span className="text-xs text-[var(--ns-danger)]">
                {(deploys.error as Error).message}
              </span>
            ) : null}
            <span className="text-xs text-[var(--ns-text-muted)]">
              服务名必须与 Nacos 服务名完全一致；地址按实例 IP 自动匹配 Spug 主机
            </span>
          </div>
        </DialogBody>
        <DialogFooter>
          {apps.isLoading ? <Spinner /> : null}
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={save} disabled={apps.isLoading || appId <= 0}>
            保存
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
