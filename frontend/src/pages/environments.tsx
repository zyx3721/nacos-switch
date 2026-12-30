import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Download, Plus, Search } from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  type Environment,
  type NginxTarget,
  type SpugConfig,
  type SpugVersionInfo,
} from '@/lib/api';
import {
  enabledPayload,
  environmentBatchBundleCount,
  environmentBatchPlanCount,
  environmentExportColumns,
  environmentToForm,
  nextCopyName,
  normalizeBatchBundles,
  type EnvironmentSortKey,
} from '@/lib/environment';
import { nextSortState, sortRows, type SortState } from '@/lib/table-sort';
import { SpugLogo } from '@/components/SpugLogo';
import { Button } from '@/components/ui/button';
import { Input, Select } from '@/components/ui/input';
import { Card, EmptyState, ErrorBox, PageHeader, Spinner } from '@/components/ui/primitives';
import { defaultTablePageSize, tableEffectivePageSize } from '@/components/ui/pagination-constants';
import { EnvironmentTable } from '@/components/environments/environment-table';
import {
  EnvironmentDialog,
  emptyEnvironmentForm,
  type EnvironmentForm,
} from '@/components/dialogs/environment-dialog';
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';
import { ExportDialog } from '@/components/dialogs/export-dialog';
import { BatchPlanDialog } from '@/components/dialogs/batch-plan-dialog';
import { BatchBundleDialog } from '@/components/dialogs/batch-bundle-dialog';
import { CopyPlanDialog } from '@/components/dialogs/copy-plan-dialog';
import { SpugConfigDialog } from '@/components/dialogs/spug-config-dialog';
import { SpugBindingDialog } from '@/components/dialogs/spug-binding-dialog';

export function EnvironmentsPage() {
  const queryClient = useQueryClient();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<Environment | null>(null);
  const [copySource, setCopySource] = useState<Environment | null>(null);
  const [deleting, setDeleting] = useState<Environment | null>(null);
  const [form, setForm] = useState<EnvironmentForm>(emptyEnvironmentForm);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(defaultTablePageSize);
  const [query, setQuery] = useState('');
  const [versionFilter, setVersionFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [sort, setSort] = useState<SortState<EnvironmentSortKey>>(null);
  const [exportOpen, setExportOpen] = useState(false);
  const [batchPlanOpen, setBatchPlanOpen] = useState(false);
  const [batchBundleOpen, setBatchBundleOpen] = useState(false);
  const [clearBatchPlanOpen, setClearBatchPlanOpen] = useState(false);
  const [copyPlanSource, setCopyPlanSource] = useState<Environment | null>(null);
  const [copyPlanSelected, setCopyPlanSelected] = useState(false);
  const [spugConfigOpen, setSpugConfigOpen] = useState(false);
  const [spugBindingOpen, setSpugBindingOpen] = useState(false);

  const environments = useQuery({
    queryKey: ['environments'],
    queryFn: () => api.get<Environment[]>('/api/environments'),
  });
  const targets = useQuery({
    queryKey: ['nginx-targets'],
    queryFn: () => api.get<NginxTarget[]>('/api/nginx-targets'),
  });
  const spugConfig = useQuery({
    queryKey: ['spug-config'],
    queryFn: () => api.get<SpugConfig>('/api/spug/config'),
  });
  const saveMutation = useMutation({
    mutationFn: async () => {
      const payload = {
        ...form,
        nginxTargetId: form.nginxTargetIds[0] ?? null,
        nginxTargetIds: form.nginxTargetIds,
      };
      if (editing) {
        return api.put<Environment>(`/api/environments/${editing.id}`, payload);
      }
      if (copySource) {
        const created = await api.post<Environment>(`/api/environments/${copySource.id}/copy`, {
          copyBatchPlan: copyPlanSelected,
        });
        try {
          return await api.put<Environment>(`/api/environments/${created.id}`, payload);
        } catch (error) {
          await api.del(`/api/environments/${created.id}`).catch(() => undefined);
          throw error;
        }
      }
      return api.post<Environment>('/api/environments', payload);
    },
    onSuccess: () => {
      toast.success(`环境 ${editing?.name ?? form.name} ${editing ? '已更新' : '已创建'}`);
      setDialogOpen(false);
      setEditing(null);
      setCopySource(null);
      setCopyPlanSelected(false);
      void queryClient.invalidateQueries({ queryKey: ['environments'] });
      void queryClient.invalidateQueries({ queryKey: ['dashboard'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const testMutation = useMutation({
    mutationFn: (id: number) =>
      api.post<{ ok: boolean; message: string; elapsedMs: number }>(`/api/environments/${id}/test`),
    onSuccess: result => {
      if (result.ok) toast.success(`${result.message}（${result.elapsedMs} ms）`);
      else toast.error(result.message);
      void queryClient.invalidateQueries({ queryKey: ['environments'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const batchPlanCheckMutation = useMutation({
    mutationFn: ({ payload, envId }: { payload: EnvironmentForm; envId: number | null }) =>
      api.post<{ ok: boolean; message: string; elapsedMs: number }>(
        '/api/environments/test',
        {
          ...payload,
          envId,
        },
        { timeoutMs: 10000 }
      ),
    onSuccess: result => {
      if (!result.ok) {
        toast.error(result.message);
        return;
      }
      setBatchPlanOpen(true);
    },
    onError: error => toast.error((error as Error).message),
  });

  const spugBindingCheckMutation = useMutation({
    mutationFn: () => api.post<SpugVersionInfo>('/api/spug/test', {}, { timeoutMs: 10000 }),
    onSuccess: () => setSpugBindingOpen(true),
    onError: error => toast.error((error as Error).message),
  });

  const toggleMutation = useMutation({
    mutationFn: (environment: Environment) =>
      api.put<Environment>(
        `/api/environments/${environment.id}`,
        enabledPayload(environment, !environment.enabled)
      ),
    onSuccess: (_result, environment) => {
      toast.success(`环境 ${environment.name} ${environment.enabled ? '已停用' : '已启用'}`);
      void queryClient.invalidateQueries({ queryKey: ['environments'] });
      void queryClient.invalidateQueries({ queryKey: ['dashboard'] });
    },
    onError: (error, environment) =>
      toast.error(
        `环境 ${environment.name} ${environment.enabled ? '停用' : '启用'}失败：${(error as Error).message}`
      ),
  });

  const deleteMutation = useMutation({
    mutationFn: (environment: Environment) => api.del(`/api/environments/${environment.id}`),
    onSuccess: (_result, environment) => {
      toast.success(`环境 ${environment.name} 已删除`);
      setDeleting(null);
      void queryClient.invalidateQueries({ queryKey: ['environments'] });
      void queryClient.invalidateQueries({ queryKey: ['dashboard'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const resetTestState = () => {
    setBatchPlanOpen(false);
    setBatchBundleOpen(false);
    setClearBatchPlanOpen(false);
  };

  const openCreate = () => {
    setEditing(null);
    setCopySource(null);
    setCopyPlanSelected(false);
    setForm({ ...emptyEnvironmentForm });
    resetTestState();
    setDialogOpen(true);
  };

  const openEdit = (environment: Environment) => {
    setEditing(environment);
    setCopySource(null);
    setCopyPlanSelected(false);
    setForm(environmentToForm(environment));
    resetTestState();
    setDialogOpen(true);
  };

  const openCopyWithPlan = (environment: Environment, copyBatchPlan: boolean) => {
    setEditing(null);
    setCopySource(environment);
    setCopyPlanSelected(copyBatchPlan);
    setForm({
      ...environmentToForm(environment),
      name: nextCopyName(environment, environments.data ?? []),
      batchPlan: copyBatchPlan ? (environment.batchPlan ?? {}) : {},
      batchBundles: copyBatchPlan
        ? (environment.batchBundles ?? []).map(bundle => ({
            ...(bundle.name ? { name: bundle.name } : {}),
            services: [...bundle.services],
          }))
        : [],
      enabled: false,
    });
    resetTestState();
    setDialogOpen(true);
  };

  const openCopy = (environment: Environment) => {
    if (environmentBatchPlanCount(environment.batchPlan) > 0) {
      setCopyPlanSource(environment);
      return;
    }
    openCopyWithPlan(environment, false);
  };

  const closeDialog = () => {
    setDialogOpen(false);
    setEditing(null);
    setCopySource(null);
    setCopyPlanSelected(false);
    resetTestState();
  };

  const update = <K extends keyof EnvironmentForm>(key: K, value: EnvironmentForm[K]) =>
    setForm(previous => ({ ...previous, [key]: value }));

  const rows = (environments.data ?? []).filter(environment => {
    const keyword = query.trim().toLowerCase();
    if (keyword) {
      const haystack =
        `${environment.name} ${environment.version} ${environment.serverUrl} ${environment.namespace} ${environment.group} ${environment.cluster} ${environment.remark}`.toLowerCase();
      if (!haystack.includes(keyword)) return false;
    }
    if (versionFilter && environment.version !== versionFilter) return false;
    if (statusFilter === 'enabled' && !environment.enabled) return false;
    if (statusFilter === 'disabled' && environment.enabled) return false;
    return true;
  });
  const sortedRows = sortRows(rows, sort, (environment, key, index) => {
    switch (key) {
      case 'index':
        return index;
      case 'name':
        return environment.name;
      case 'version':
        return environment.version;
      case 'serverUrl':
        return environment.serverUrl;
      case 'namespace':
        return environment.namespace;
      case 'group':
        return environment.group;
      case 'cluster':
        return environment.cluster;
      case 'remark':
        return environment.remark;
    }
  });
  const effectivePageSize = tableEffectivePageSize(pageSize, sortedRows.length);
  const currentPage = Math.min(page, Math.max(1, Math.ceil(sortedRows.length / effectivePageSize)));
  const pagedEnvironments = sortedRows.slice(
    (currentPage - 1) * effectivePageSize,
    currentPage * effectivePageSize
  );

  const changeSort = (key: EnvironmentSortKey) => {
    setSort(current => nextSortState(current, key));
    setPage(1);
  };
  const indexDescending = sort?.key === 'index' && sort.direction === 'desc';

  const openExport = () => {
    if (rows.length === 0) {
      toast.error('没有可导出的环境');
      return;
    }
    setExportOpen(true);
  };

  return (
    <div className="ns-page">
      <PageHeader
        className="mb-1"
        title="环境配置"
        description="保存多套 Nacos 环境，切换后用于实例加载与批量操作"
      />

      {environments.error ? <ErrorBox message={(environments.error as Error).message} /> : null}

      <Card className="ns-fill ns-data-card overflow-hidden">
        <div
          className="ns-hidden-scrollbar flex shrink-0 flex-nowrap items-center gap-3 overflow-x-auto border-b p-3"
          style={{ borderColor: 'var(--ns-border)' }}
        >
          <div className="relative min-w-56 flex-1 sm:max-w-96">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ns-text-muted)]" />
            <Input
              aria-label="搜索环境"
              className="ns-search-input"
              value={query}
              onChange={event => {
                setQuery(event.target.value);
                setPage(1);
              }}
              placeholder="名称、地址、命名空间、分组、集群、备注"
            />
          </div>
          <div className="w-32 shrink-0">
            <Select
              aria-label="版本"
              placeholder="版本"
              value={versionFilter}
              clearable
              onChange={event => {
                setVersionFilter(event.target.value);
                setPage(1);
              }}
            >
              <option value="1.x">1.x</option>
              <option value="2.x">2.x</option>
              <option value="3.x">3.x</option>
            </Select>
          </div>
          <div className="w-32 shrink-0">
            <Select
              aria-label="状态"
              placeholder="状态"
              value={statusFilter}
              clearable
              onChange={event => {
                setStatusFilter(event.target.value);
                setPage(1);
              }}
            >
              <option value="enabled">启用</option>
              <option value="disabled">停用</option>
            </Select>
          </div>
          <Button variant="outline" className="ns-btn-accent-outline shrink-0" onClick={openExport}>
            <Download /> 导出
          </Button>
          <Button
            variant="outline"
            className="ns-btn-accent-outline shrink-0"
            onClick={() => setSpugConfigOpen(true)}
          >
            <SpugLogo size={16} /> Spug 设置
          </Button>
          <div className="ml-auto flex shrink-0 items-center gap-2">
            <Button onClick={openCreate}>
              <Plus /> 添加环境
            </Button>
            <span className="ml-1 text-xs text-[var(--ns-text-muted)]">共 {rows.length} 个</span>
          </div>
        </div>

        {environments.isLoading ? (
          <div className="flex items-center gap-2 px-5 py-10 text-sm text-slate-400">
            <Spinner /> 加载中
          </div>
        ) : rows.length === 0 ? (
          <EmptyState
            title={environments.data?.length ? '没有匹配的环境' : '暂无环境'}
            description={
              environments.data?.length ? '调整搜索或筛选条件' : '请先点击卡片右上角添加环境'
            }
          />
        ) : (
          <EnvironmentTable
            environments={pagedEnvironments}
            targets={targets.data ?? []}
            sort={sort}
            page={currentPage}
            pageSize={pageSize}
            total={rows.length}
            indexDescending={indexDescending}
            testPending={testMutation.isPending}
            togglePending={toggleMutation.isPending}
            onSort={changeSort}
            onPageChange={setPage}
            onPageSizeChange={size => {
              setPageSize(size);
              setPage(1);
            }}
            onEdit={openEdit}
            onCopy={openCopy}
            onTest={environment => testMutation.mutate(environment.id)}
            onToggle={environment => toggleMutation.mutate(environment)}
            onDelete={setDeleting}
          />
        )}
      </Card>

      <EnvironmentDialog
        open={dialogOpen}
        editing={editing}
        copySource={copySource}
        form={form}
        targets={targets.data ?? []}
        saving={saveMutation.isPending}
        testing={batchPlanCheckMutation.isPending}
        batchPlanCount={environmentBatchPlanCount(form.batchPlan)}
        batchBundleCount={environmentBatchBundleCount(form.batchBundles)}
        spugDeployCount={form.spugBindings.reduce(
          (total, binding) => total + Object.keys(binding.serviceDeploys ?? {}).length,
          0
        )}
        spugEnabled={Boolean(spugConfig.data?.enabled)}
        spugTesting={spugBindingCheckMutation.isPending}
        onOpenChange={open => (open ? setDialogOpen(true) : closeDialog())}
        onChange={update}
        onOpenBatchPlan={() => {
          if (!form.serverUrl.trim()) {
            toast.error('请先填写服务地址');
            return;
          }
          batchPlanCheckMutation.mutate({
            payload: form,
            envId: editing?.id ?? null,
          });
        }}
        onClearBatchPlan={() => setClearBatchPlanOpen(true)}
        onOpenBatchBundles={() => setBatchBundleOpen(true)}
        onClearBatchBundles={() => {
          update('batchBundles', []);
          toast.success('分批联动组已清除，保存环境后生效');
        }}
        onOpenSpugBinding={() => {
          if (!spugConfig.data?.enabled) {
            toast.error('请先在 Spug 设置中启用 Spug');
            return;
          }
          spugBindingCheckMutation.mutate();
        }}
        onClearSpugBinding={() => {
          update('spugBindings', []);
          update('spugHostAliases', {});
          toast.success('Spug 绑定已清除，保存环境后生效');
        }}
        onSave={() => saveMutation.mutate()}
      />

      <SpugConfigDialog open={spugConfigOpen} onOpenChange={setSpugConfigOpen} />

      <SpugBindingDialog
        open={spugBindingOpen}
        environmentId={editing?.id ?? null}
        form={form}
        cacheMinutes={spugConfig.data?.cacheMinutes ?? 60}
        onOpenChange={setSpugBindingOpen}
        onSave={bindings => {
          update('spugBindings', bindings);
          toast.success('Spug 发布联动已更新，保存环境后生效');
        }}
      />

      <BatchPlanDialog
        open={batchPlanOpen}
        environmentId={editing?.id ?? null}
        form={form}
        plan={form.batchPlan}
        onOpenChange={setBatchPlanOpen}
        onSave={plan => {
          update('batchPlan', plan);
          update('batchBundles', normalizeBatchBundles(plan, form.batchBundles));
          toast.success('分批计划已更新，保存环境后生效');
        }}
      />

      <BatchBundleDialog
        open={batchBundleOpen}
        plan={form.batchPlan}
        bundles={form.batchBundles}
        onOpenChange={setBatchBundleOpen}
        onSave={bundles => {
          update('batchBundles', bundles);
          toast.success('分批联动组已更新，保存环境后生效');
        }}
      />

      <CopyPlanDialog
        open={Boolean(copyPlanSource)}
        environmentName={copyPlanSource?.name ?? ''}
        onOpenChange={open => !open && setCopyPlanSource(null)}
        onChoose={copyBatchPlan => {
          const source = copyPlanSource;
          setCopyPlanSource(null);
          if (source) openCopyWithPlan(source, copyBatchPlan);
        }}
      />

      <ConfirmDialog
        open={clearBatchPlanOpen}
        title="清除实例分批计划"
        description="清除后相关服务恢复手动选择"
        detail={`确定清除环境「${editing?.name || form.name || '当前环境'}」的全部分批计划吗？保存环境后生效`}
        confirmText="确认清除"
        busy={false}
        onOpenChange={open => !open && setClearBatchPlanOpen(false)}
        onConfirm={() => {
          update('batchPlan', {});
          update('batchBundles', []);
          setClearBatchPlanOpen(false);
          toast.success('分批计划已清除，保存环境后生效');
        }}
      />

      <ConfirmDialog
        open={Boolean(deleting)}
        title="删除环境"
        description="删除后不可恢复，且该环境不再用于实例操作"
        detail={`确认删除环境「${deleting?.name ?? ''}」吗？`}
        busy={deleteMutation.isPending}
        onOpenChange={open => !open && setDeleting(null)}
        onConfirm={() => deleting && deleteMutation.mutate(deleting)}
      />

      <ExportDialog
        open={exportOpen}
        onOpenChange={setExportOpen}
        title="环境配置"
        description={`将当前筛选后的 ${sortedRows.length} 条环境进行导出`}
        filenamePrefix="环境配置"
        items={sortedRows}
        columns={environmentExportColumns}
        successText={`已导出 ${sortedRows.length} 条环境`}
        onExported={async count => {
          await api.post('/api/audit', {
            module: 'environments',
            action: '导出 nacos 环境',
            target: `${count} 条`,
            detail: '所有 nacos 环境已导出',
          });
        }}
      />
    </div>
  );
}
