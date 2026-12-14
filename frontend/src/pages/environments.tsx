import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  CheckCircle2,
  Copy,
  Download,
  Pencil,
  PlugZap,
  Plus,
  Search,
  Trash2,
  XCircle,
} from 'lucide-react';
import { toast } from 'sonner';
import { api, type Environment, type NginxTarget } from '@/lib/api';
import { type ExportColumn } from '@/lib/export-data';
import { nextSortState, rowNumberForDisplay, sortRows, type SortState } from '@/lib/table-sort';
import { Button } from '@/components/ui/button';
import { Input, Select } from '@/components/ui/input';
import { Card, EmptyState, ErrorBox, PageHeader, Spinner } from '@/components/ui/primitives';
import { Pagination } from '@/components/ui/pagination';
import { defaultTablePageSize, tableEffectivePageSize } from '@/components/ui/pagination-constants';
import { SortableHeader } from '@/components/ui/sortable-header';
import { BindingTag, EnabledTag } from '@/components/status';
import {
  EnvironmentDialog,
  emptyEnvironmentForm,
  type EnvironmentForm,
} from '@/components/dialogs/environment-dialog';
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';
import { ExportDialog } from '@/components/dialogs/export-dialog';
import { AppTooltip } from '@/components/feedback/app-tooltip';

function environmentTargetIDs(environment: Environment): number[] {
  if (environment.nginxTargetIds?.length) return environment.nginxTargetIds;
  return environment.nginxTargetId ? [environment.nginxTargetId] : [];
}

function environmentToForm(environment: Environment): EnvironmentForm {
  return {
    name: environment.name,
    version: environment.version,
    serverUrl: environment.serverUrl,
    namespace: environment.namespace,
    group: environment.group,
    cluster: environment.cluster,
    username: environment.username,
    password: '',
    accessToken: '',
    parallel: environment.parallel,
    offlineVerifyBufferSec: environment.offlineVerifyBufferSec ?? environment.verifyBufferSec ?? 10,
    offlineVerifyIntervalSec:
      environment.offlineVerifyIntervalSec ?? environment.verifyIntervalSec ?? 5,
    offlineVerifyMaxAttempts:
      environment.offlineVerifyMaxAttempts ?? environment.verifyMaxAttempts ?? 4,
    offlineVerifyMultiplier: environment.offlineVerifyMultiplier ?? 3,
    onlineVerifyIntervalSec: environment.onlineVerifyIntervalSec ?? 5,
    onlineVerifyMaxAttempts: environment.onlineVerifyMaxAttempts ?? 4,
    nginxTargetIds: environmentTargetIDs(environment),
    enabled: environment.enabled,
    remark: environment.remark,
  };
}

function nextCopyName(source: Environment, all: Environment[]): string {
  const base = `${source.name} 副本`;
  const names = new Set(all.map(item => item.name));
  if (!names.has(base)) return base;
  for (let index = 2; ; index += 1) {
    const candidate = `${base} ${index}`;
    if (!names.has(candidate)) return candidate;
  }
}

function targetNames(targets: NginxTarget[], ids: number[] | undefined): string {
  const names = (ids ?? []).map(id => targets.find(item => item.id === id)?.name ?? `#${id}`);
  return names.length ? names.join('、') : '-';
}

type EnvironmentSortKey =
  'index' | 'name' | 'version' | 'serverUrl' | 'namespace' | 'group' | 'cluster' | 'remark';

const environmentExportColumns: ExportColumn<Environment>[] = [
  { id: 'index', header: '序号', value: (_item, index) => index + 1 },
  { id: 'name', header: '名称', value: item => item.name },
  { id: 'version', header: '版本', value: item => item.version },
  { id: 'serverUrl', header: '地址', value: item => item.serverUrl },
  { id: 'namespace', header: '命名空间', value: item => item.namespace },
  { id: 'group', header: '分组', value: item => item.group },
  { id: 'cluster', header: '集群', value: item => item.cluster },
  {
    id: 'nginxTarget',
    header: 'nginx 目标',
    value: item => {
      const count = environmentTargetIDs(item).length;
      return count ? `已绑定 ${count} 个` : '未绑定';
    },
  },
  { id: 'enabled', header: '状态', value: item => (item.enabled ? '启用' : '停用') },
  { id: 'remark', header: '备注', value: item => item.remark || '-' },
];

function enabledPayload(environment: Environment, enabled: boolean) {
  return {
    name: environment.name,
    version: environment.version,
    serverUrl: environment.serverUrl,
    namespace: environment.namespace,
    group: environment.group,
    cluster: environment.cluster,
    username: environment.username,
    parallel: environment.parallel,
    offlineVerifyBufferSec: environment.offlineVerifyBufferSec ?? environment.verifyBufferSec ?? 10,
    offlineVerifyIntervalSec:
      environment.offlineVerifyIntervalSec ?? environment.verifyIntervalSec ?? 5,
    offlineVerifyMaxAttempts:
      environment.offlineVerifyMaxAttempts ?? environment.verifyMaxAttempts ?? 4,
    offlineVerifyMultiplier: environment.offlineVerifyMultiplier ?? 3,
    onlineVerifyIntervalSec: environment.onlineVerifyIntervalSec ?? 5,
    onlineVerifyMaxAttempts: environment.onlineVerifyMaxAttempts ?? 4,
    nginxTargetId: environment.nginxTargetId,
    nginxTargetIds: environmentTargetIDs(environment),
    enabled,
    remark: environment.remark,
  };
}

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

  const environments = useQuery({
    queryKey: ['environments'],
    queryFn: () => api.get<Environment[]>('/api/environments'),
  });
  const targets = useQuery({
    queryKey: ['nginx-targets'],
    queryFn: () => api.get<NginxTarget[]>('/api/nginx-targets'),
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
        const created = await api.post<Environment>(`/api/environments/${copySource.id}/copy`);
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

  const openCreate = () => {
    setEditing(null);
    setCopySource(null);
    setForm({ ...emptyEnvironmentForm });
    setDialogOpen(true);
  };

  const openEdit = (environment: Environment) => {
    setEditing(environment);
    setCopySource(null);
    setForm(environmentToForm(environment));
    setDialogOpen(true);
  };

  const openCopy = (environment: Environment) => {
    setEditing(null);
    setCopySource(environment);
    setForm({
      ...environmentToForm(environment),
      name: nextCopyName(environment, environments.data ?? []),
      enabled: false,
    });
    setDialogOpen(true);
  };

  const closeDialog = () => {
    setDialogOpen(false);
    setEditing(null);
    setCopySource(null);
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
          <>
            <div className="ns-table-scroll">
              <table className="ns-data-table w-full min-w-[1280px] text-center text-sm">
                <thead className="sticky top-0 z-10 bg-[var(--ns-table-head-bg)] text-center text-xs font-semibold text-[var(--ns-text-muted)] backdrop-blur">
                  <tr>
                    <SortableHeader
                      label="序号"
                      column="index"
                      sort={sort}
                      onSort={changeSort}
                      className="w-14 px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="名称"
                      column="name"
                      sort={sort}
                      onSort={changeSort}
                      className="px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="版本"
                      column="version"
                      sort={sort}
                      onSort={changeSort}
                      className="px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="地址"
                      column="serverUrl"
                      sort={sort}
                      onSort={changeSort}
                      className="px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="命名空间"
                      column="namespace"
                      sort={sort}
                      onSort={changeSort}
                      className="px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="分组"
                      column="group"
                      sort={sort}
                      onSort={changeSort}
                      className="px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="集群"
                      column="cluster"
                      sort={sort}
                      onSort={changeSort}
                      className="px-4 py-3 font-semibold"
                    />
                    <th className="px-4 py-3 font-semibold">nginx 目标</th>
                    <th className="w-28 px-4 py-3 font-semibold">状态</th>
                    <SortableHeader
                      label="备注"
                      column="remark"
                      sort={sort}
                      onSort={changeSort}
                      className="px-4 py-3 font-semibold"
                    />
                    <th className="w-[236px] px-4 py-3 font-semibold">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ns-border)]">
                  {pagedEnvironments.map((environment, index) => (
                    <tr key={environment.id} className="ns-table-row-hover">
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        {rowNumberForDisplay(
                          (currentPage - 1) * effectivePageSize + index,
                          sortedRows.length,
                          indexDescending
                        )}
                      </td>
                      <td className="whitespace-nowrap px-4 py-3 text-[var(--ns-text-muted)]">
                        {environment.name}
                      </td>
                      <td className="whitespace-nowrap px-4 py-3 text-[var(--ns-text-muted)]">
                        {environment.version}
                      </td>
                      <td className="mono whitespace-nowrap px-4 py-3 text-xs text-[var(--ns-text)]">
                        {environment.serverUrl}
                      </td>
                      <td className="whitespace-nowrap px-4 py-3 text-[var(--ns-text-muted)]">
                        {environment.namespace}
                      </td>
                      <td className="whitespace-nowrap px-4 py-3 text-[var(--ns-text-muted)]">
                        {environment.group}
                      </td>
                      <td className="whitespace-nowrap px-4 py-3 text-[var(--ns-text-muted)]">
                        {environment.cluster}
                      </td>
                      <td className="px-4 py-3">
                        <AppTooltip
                          label={
                            environmentTargetIDs(environment).length
                              ? targetNames(targets.data ?? [], environmentTargetIDs(environment))
                              : undefined
                          }
                        >
                          <BindingTag bound={environmentTargetIDs(environment).length > 0} />
                        </AppTooltip>
                      </td>
                      <td className="px-4 py-3">
                        <EnabledTag enabled={environment.enabled} />
                      </td>
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        <AppTooltip label={environment.remark || undefined} wrap className="block">
                          <span className="mx-auto block max-w-[240px] truncate">
                            {environment.remark || '-'}
                          </span>
                        </AppTooltip>
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center justify-center gap-2">
                          <AppTooltip label="编辑">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="编辑环境"
                              className="ns-row-action ns-row-action-edit"
                              onClick={() => openEdit(environment)}
                            >
                              <Pencil />
                            </Button>
                          </AppTooltip>
                          <AppTooltip label="复制">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="复制环境"
                              className="ns-row-action ns-row-action-copy"
                              onClick={() => openCopy(environment)}
                            >
                              <Copy />
                            </Button>
                          </AppTooltip>
                          <AppTooltip label="测试">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="测试环境"
                              className="ns-row-action ns-row-action-test"
                              onClick={() => testMutation.mutate(environment.id)}
                              disabled={testMutation.isPending}
                            >
                              <PlugZap />
                            </Button>
                          </AppTooltip>
                          <AppTooltip
                            label={
                              environment.enabled ? '已启用（点击停用）' : '已停用（点击启用）'
                            }
                          >
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label={environment.enabled ? '停用环境' : '启用环境'}
                              className={`ns-row-action ${
                                environment.enabled
                                  ? 'ns-row-action-success'
                                  : 'ns-row-action-warning'
                              }`}
                              onClick={() => toggleMutation.mutate(environment)}
                              disabled={toggleMutation.isPending}
                            >
                              {environment.enabled ? <CheckCircle2 /> : <XCircle />}
                            </Button>
                          </AppTooltip>
                          <AppTooltip label="删除">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="删除环境"
                              className="ns-row-action ns-row-action-delete"
                              onClick={() => setDeleting(environment)}
                            >
                              <Trash2 />
                            </Button>
                          </AppTooltip>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <Pagination
              page={currentPage}
              pageSize={pageSize}
              total={rows.length}
              onPageChange={setPage}
              onPageSizeChange={size => {
                setPageSize(size);
                setPage(1);
              }}
            />
          </>
        )}
      </Card>

      <EnvironmentDialog
        open={dialogOpen}
        editing={editing}
        copySource={copySource}
        form={form}
        targets={targets.data ?? []}
        saving={saveMutation.isPending}
        onOpenChange={open => (open ? setDialogOpen(true) : closeDialog())}
        onChange={update}
        onSave={() => saveMutation.mutate()}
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
