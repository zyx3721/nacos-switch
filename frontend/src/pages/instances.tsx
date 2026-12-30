import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Download, Search, Server, ShieldOff, ShieldCheck } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Environment, type InstanceLoadResult, type NginxTarget } from '@/lib/api';
import { cn, instanceKey } from '@/lib/utils';
import { formatErrorMessage } from '@/lib/error-message';
import { displayMetadata, instanceExportColumns, type InstanceSortKey } from '@/lib/instance';
import { useBatchPlanSelection, batchPlanStateLabel } from '@/lib/use-batch-plan-selection';
import {
  formatRefreshTime,
  instanceAutoRefreshMs,
  useInstanceAutoRefresh,
} from '@/lib/use-instance-auto-refresh';
import { nextSortState, rowNumberForDisplay, sortRows, type SortState } from '@/lib/table-sort';
import { Button } from '@/components/ui/button';
import { Input, Select } from '@/components/ui/input';
import { Badge, Card, EmptyState, PageHeader, Spinner } from '@/components/ui/primitives';
import { Pagination } from '@/components/ui/pagination';
import { defaultTablePageSize, tableEffectivePageSize } from '@/components/ui/pagination-constants';
import { SortableHeader } from '@/components/ui/sortable-header';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { ExportDialog } from '@/components/dialogs/export-dialog';
import { InstanceActionDialog } from '@/components/dialogs/instance-action-dialog';
import { useOperationProgress } from '@/components/operations/operation-progress-provider';
import { EnvironmentSelect } from '@/components/instances/environment-select';
import { BatchPlanAdjustAction } from '@/components/instances/batch-plan-adjust-action';
import { BatchBundleLinkageControl } from '@/components/instances/batch-bundle-linkage-control';
import { InstanceAutoRefreshControl } from '@/components/instances/auto-refresh-control';
import { SpugReleaseAction } from '@/components/instances/spug-release-action';

export function InstancesPage() {
  const queryClient = useQueryClient();
  const { openOperation } = useOperationProgress();
  const [selectedEnvId, setSelectedEnvId] = useState<number | null>(null);
  const [query, setQuery] = useState('');
  const [health, setHealth] = useState('');
  const [online, setOnline] = useState('');
  const [instanceType, setInstanceType] = useState('');
  const [sort, setSort] = useState<SortState<InstanceSortKey>>(null);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(defaultTablePageSize);
  const [action, setAction] = useState<'online' | 'offline' | null>(null);
  const [batchBundleLinkage, setBatchBundleLinkage] = useState(true);
  const [nginxTargetIds, setNginxTargetIds] = useState<number[]>([]);
  const [note, setNote] = useState('');
  const [exportOpen, setExportOpen] = useState(false);
  const autoRefresh = useInstanceAutoRefresh();

  const environments = useQuery({
    queryKey: ['environments'],
    queryFn: () => api.get<Environment[]>('/api/environments'),
  });
  const targets = useQuery({
    queryKey: ['nginx-targets'],
    queryFn: () => api.get<NginxTarget[]>('/api/nginx-targets'),
  });
  useEffect(() => {
    if (selectedEnvId || !environments.data?.length) return;
    const saved = Number(window.localStorage.getItem('ns.envId'));
    const match =
      environments.data.find(item => item.id === saved) ??
      environments.data.find(item => item.enabled) ??
      environments.data[0];
    setSelectedEnvId(match.id);
  }, [environments.data, selectedEnvId]);

  const environment = environments.data?.find(item => item.id === selectedEnvId);

  const instancesQuery = useQuery({
    queryKey: ['instances', selectedEnvId],
    queryFn: () => api.get<InstanceLoadResult>(`/api/environments/${selectedEnvId}/instances`),
    enabled: !!selectedEnvId,
    refetchInterval:
      autoRefresh.enabled && action === null && !exportOpen ? instanceAutoRefreshMs : false,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: autoRefresh.enabled && action === null && !exportOpen,
  });

  useEffect(() => {
    if (!instancesQuery.error || instancesQuery.data) return;
    toast.error(formatErrorMessage(instancesQuery.error, '加载实例失败'), {
      id: 'instances-load-error',
    });
  }, [instancesQuery.error, instancesQuery.data]);

  const updateAutoRefresh = (next: boolean) => {
    autoRefresh.toggle(next);
    if (next) void instancesQuery.refetch();
  };

  const filtered = useMemo(() => {
    const rows = instancesQuery.data?.instances ?? [];
    const keyword = query.trim().toLowerCase();
    return rows.filter(instance => {
      if (keyword) {
        const haystack = [
          instance.serviceName,
          instance.cluster,
          `${instance.ip}:${instance.port}`,
          String(instance.weight),
          displayMetadata(instance.metadata),
        ]
          .join(' ')
          .toLowerCase();
        if (!haystack.includes(keyword)) return false;
      }
      if (health === 'healthy' && !instance.healthy) return false;
      if (health === 'unhealthy' && instance.healthy) return false;
      if (online === 'online' && !instance.enabled) return false;
      if (online === 'offline' && instance.enabled) return false;
      if (instanceType === 'ephemeral' && !instance.ephemeral) return false;
      if (instanceType === 'persistent' && instance.ephemeral) return false;
      return true;
    });
  }, [instancesQuery.data, query, health, online, instanceType]);

  useEffect(() => {
    setSelected(previous => {
      const available = new Set(filtered.map(instanceKey));
      const next = new Set<string>();
      for (const key of previous) {
        if (available.has(key)) next.add(key);
      }
      return next;
    });
  }, [filtered]);

  const sortedRows = useMemo(
    () =>
      sortRows(filtered, sort, (instance, key, index) => {
        switch (key) {
          case 'index':
            return index;
          case 'serviceName':
            return instance.serviceName;
          case 'cluster':
            return instance.cluster;
          case 'address':
            return `${instance.ip}:${instance.port}`;
          case 'weight':
            return instance.weight;
        }
      }),
    [filtered, sort]
  );

  const effectivePageSize = tableEffectivePageSize(pageSize, sortedRows.length);

  const paged = useMemo(
    () => sortedRows.slice((page - 1) * effectivePageSize, page * effectivePageSize),
    [sortedRows, page, effectivePageSize]
  );

  const changeSort = (key: InstanceSortKey) => {
    setSort(current => nextSortState(current, key));
    setPage(1);
  };
  const indexDescending = sort?.key === 'index' && sort.direction === 'desc';

  const batchPlans = instancesQuery.data?.batchPlans ?? {};
  const batchBundles = instancesQuery.data?.batchBundles ?? environment?.batchBundles ?? [];
  const planSelection = useBatchPlanSelection({
    plans: batchPlans,
    bundles: batchBundleLinkage ? batchBundles : [],
    instances: instancesQuery.data?.instances ?? [],
    paged,
    selected,
    setSelected,
  });
  const { allPagedSelected, toggleAll, toggleOne } = planSelection;

  useEffect(() => {
    const maxPage = Math.max(1, Math.ceil(filtered.length / effectivePageSize));
    if (page > maxPage) setPage(maxPage);
  }, [filtered.length, page, effectivePageSize]);

  const selectedInstances = useMemo(
    () => filtered.filter(instance => selected.has(instanceKey(instance))),
    [filtered, selected]
  );
  const batchPlanSummary = planSelection.planSummary(selectedInstances);
  const lastUpdated = formatRefreshTime(instancesQuery.dataUpdatedAt);

  const createOperation = useMutation({
    mutationFn: (nextAction: 'online' | 'offline') =>
      api.post<{ operationId: number }>('/api/operations', {
        envId: selectedEnvId,
        action: nextAction,
        instances: selectedInstances,
        nginxTargetIds,
        note,
      }),
    onSuccess: (result, nextAction) => {
      toast.success(
        nextAction === 'online'
          ? '已提交批量上线操作，可在顶栏查看后台进度'
          : '已提交批量下线操作，可在顶栏查看后台进度'
      );
      setAction(null);
      setNote('');
      openOperation(result.operationId);
      setSelected(new Set());
      void queryClient.invalidateQueries({ queryKey: ['operations'] });
    },
    onError: error => toast.error(`执行失败：${(error as Error).message}`),
  });

  const openAction = (nextAction: 'online' | 'offline') => {
    if (!selectedInstances.length) {
      toast.error('请先选择实例');
      return;
    }
    setAction(nextAction);
    setNginxTargetIds(
      environment?.nginxTargetIds?.length
        ? environment.nginxTargetIds
        : environment?.nginxTargetId
          ? [environment.nginxTargetId]
          : []
    );
  };

  const openExport = () => {
    if (filtered.length === 0) {
      toast.error('没有可导出的实例');
      return;
    }
    setExportOpen(true);
  };

  return (
    <div className="ns-page">
      <PageHeader
        className="mb-1"
        title="实例管理"
        description={
          instancesQuery.data
            ? `服务 ${instancesQuery.data.services} 个 · 实例 ${instancesQuery.data.instances.length} 个 · 耗时 ${instancesQuery.data.elapsedMs} ms${lastUpdated ? ` · 更新于 ${lastUpdated}` : ''}`
            : '按环境加载全部服务与实例，选择后批量上线或下线'
        }
        actions={
          <>
            <EnvironmentSelect
              environments={environments.data ?? []}
              value={selectedEnvId}
              onChange={value => {
                setSelectedEnvId(value);
                setBatchBundleLinkage(true);
                setSelected(new Set());
                setPage(1);
                window.localStorage.setItem('ns.envId', String(value ?? ''));
              }}
            />
            <BatchPlanAdjustAction
              environmentId={selectedEnvId}
              environmentName={environment?.name ?? ''}
              enabled={Boolean(selectedEnvId && environment?.hasBatchPlan)}
            />
            <BatchBundleLinkageControl
              environmentId={selectedEnvId}
              hasBatchPlan={Boolean(environment?.hasBatchPlan)}
              hasBatchBundles={batchBundles.length > 0}
              enabled={batchBundleLinkage}
              onChange={setBatchBundleLinkage}
            />
            <InstanceAutoRefreshControl
              enabled={autoRefresh.enabled}
              fetching={instancesQuery.isFetching}
              error={instancesQuery.error}
              hasData={Boolean(instancesQuery.data)}
              onChange={updateAutoRefresh}
            />
          </>
        }
      />

      <Card className="ns-fill ns-data-card overflow-hidden">
        <div
          className="ns-hidden-scrollbar flex shrink-0 flex-nowrap items-center gap-3 overflow-x-auto border-b p-3"
          style={{ borderColor: 'var(--ns-border)' }}
        >
          <div className="relative min-w-56 flex-1 sm:max-w-96">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ns-text-muted)]" />
            <Input
              aria-label="搜索实例"
              className="ns-search-input"
              value={query}
              onChange={event => {
                setQuery(event.target.value);
                setPage(1);
              }}
              placeholder="服务名、集群、地址、权重、元数据"
            />
          </div>
          <div className="w-32 shrink-0">
            <Select
              aria-label="健康状态"
              placeholder="健康状态"
              value={health}
              clearable
              onChange={event => {
                setHealth(event.target.value);
                setPage(1);
              }}
            >
              <option value="healthy">健康</option>
              <option value="unhealthy">异常</option>
            </Select>
          </div>
          <div className="w-32 shrink-0">
            <Select
              aria-label="上线状态"
              placeholder="上线状态"
              value={online}
              clearable
              onChange={event => {
                setOnline(event.target.value);
                setPage(1);
              }}
            >
              <option value="online">在线</option>
              <option value="offline">离线</option>
            </Select>
          </div>
          <div className="w-32 shrink-0">
            <Select
              aria-label="实例类型"
              placeholder="实例类型"
              value={instanceType}
              clearable
              onChange={event => {
                setInstanceType(event.target.value);
                setPage(1);
              }}
            >
              <option value="ephemeral">临时</option>
              <option value="persistent">持久化</option>
            </Select>
          </div>
          <Button variant="outline" className="ns-btn-accent-outline shrink-0" onClick={openExport}>
            <Download /> 导出
          </Button>
          <div className="ml-auto flex shrink-0 items-center gap-2">
            {environment && !environment.enabled ? (
              <Badge tone="yellow">环境已停用，仅可查看</Badge>
            ) : null}
            <SpugReleaseAction
              envId={selectedEnvId ?? 0}
              instances={selectedInstances}
              requireOffline={environment?.spugRequireOffline ?? true}
              enabled={Boolean(environment?.hasSpugBinding && selectedEnvId)}
            />
            <Button
              variant="success"
              onClick={() => openAction('online')}
              disabled={!selectedInstances.length}
            >
              <ShieldCheck /> 上线
            </Button>
            <Button
              variant="danger"
              onClick={() => openAction('offline')}
              disabled={!selectedInstances.length}
            >
              <ShieldOff /> 下线
            </Button>
            <span className="ml-1 text-xs text-[var(--ns-text-muted)]">
              共 {filtered.length} 个
            </span>
          </div>
        </div>

        {instancesQuery.data?.warnings?.length || instancesQuery.data?.batchWarnings?.length ? (
          <div className="space-y-1 border-b px-3 py-2" style={{ borderColor: 'var(--ns-border)' }}>
            {[
              ...(instancesQuery.data?.warnings ?? []),
              ...(instancesQuery.data?.batchWarnings ?? []),
            ].map((warning, index) => (
              <p key={`${warning}-${index}`} className="text-xs text-[var(--ns-warning)]">
                {warning}
              </p>
            ))}
          </div>
        ) : null}
        {instancesQuery.isLoading ? (
          <div className="flex flex-1 items-center justify-center gap-2 px-5 py-10 text-sm text-[var(--ns-text-muted)]">
            <Spinner /> 加载实例
          </div>
        ) : filtered.length === 0 ? (
          <EmptyState
            title={
              instancesQuery.error
                ? '实例加载失败'
                : instancesQuery.data
                  ? '没有匹配的实例'
                  : '暂无服务实例'
            }
            description={
              instancesQuery.error
                ? '请检查服务状态后点击刷新重试'
                : instancesQuery.data
                  ? '调整搜索或筛选条件'
                  : '请先选择环境，或在服务端注册服务实例'
            }
          />
        ) : (
          <>
            <div className="ns-table-scroll">
              <table className="ns-data-table w-full min-w-[1080px] text-center text-sm">
                <thead className="sticky top-0 z-10 bg-[var(--ns-table-head-bg)] text-center text-xs font-semibold text-[var(--ns-text-muted)] backdrop-blur">
                  <tr>
                    <th className="w-12 px-4 py-3">
                      <input
                        type="checkbox"
                        aria-label="全选"
                        checked={allPagedSelected}
                        onChange={toggleAll}
                        className="h-4 w-4 cursor-pointer accent-blue-600"
                      />
                    </th>
                    <SortableHeader
                      label="序号"
                      column="index"
                      sort={sort}
                      onSort={changeSort}
                      className="w-14 px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="服务"
                      column="serviceName"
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
                    <SortableHeader
                      label="地址"
                      column="address"
                      sort={sort}
                      onSort={changeSort}
                      className="px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="权重"
                      column="weight"
                      sort={sort}
                      onSort={changeSort}
                      className="px-4 py-3 font-semibold"
                    />
                    <th className="px-4 py-3 font-semibold">健康</th>
                    <th className="px-4 py-3 font-semibold">上下线</th>
                    <th className="px-4 py-3 font-semibold">类型</th>
                    <th className="px-4 py-3 font-semibold">元数据</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ns-border)]">
                  {paged.map((instance, index) => {
                    const key = instanceKey(instance);
                    const checked = selected.has(key);
                    const metadata = displayMetadata(instance.metadata);
                    const plan = planSelection.planInfo(instance);
                    return (
                      <tr
                        key={key}
                        className={cn(
                          'ns-table-row-hover cursor-pointer',
                          checked && 'ns-table-row-selected'
                        )}
                        onClick={() => toggleOne(instance)}
                      >
                        <td className="px-4 py-3" onClick={event => event.stopPropagation()}>
                          <input
                            type="checkbox"
                            aria-label={`选择 ${instance.serviceName} ${instance.ip}:${instance.port}`}
                            checked={checked}
                            onChange={() => toggleOne(instance)}
                            className="h-4 w-4 cursor-pointer accent-blue-600"
                          />
                        </td>
                        <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                          {rowNumberForDisplay(
                            (page - 1) * effectivePageSize + index,
                            sortedRows.length,
                            indexDescending
                          )}
                        </td>
                        <td className="px-4 py-3">
                          <div className="flex flex-wrap items-center justify-center gap-1.5">
                            <span className="inline-flex items-center gap-1.5 rounded-md bg-[var(--ns-control-bg)] px-2.5 py-1.5 text-sm font-medium text-[var(--ns-accent-strong)] transition hover:bg-[var(--ns-accent-soft)]">
                              <Server className="h-3.5 w-3.5 opacity-70" />
                              {instance.serviceName}
                            </span>
                            {plan ? (
                              <AppTooltip label={batchPlanStateLabel(plan.group.state)}>
                                <Badge tone={planSelection.badgeTone(plan.group.state)}>
                                  {plan.group.label}
                                </Badge>
                              </AppTooltip>
                            ) : null}
                          </div>
                        </td>
                        <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                          {instance.cluster}
                        </td>
                        <td className="mono px-4 py-3 text-xs text-[var(--ns-text)]">
                          {instance.ip}:{instance.port}
                        </td>
                        <td className="px-4 py-3 text-[var(--ns-text-muted)]">{instance.weight}</td>
                        <td className="px-4 py-3">
                          <Badge tone={instance.healthy ? 'green' : 'red'} dot>
                            {instance.healthy ? '健康' : '异常'}
                          </Badge>
                        </td>
                        <td className="px-4 py-3">
                          <Badge tone={instance.enabled ? 'blue' : 'slate'} dot>
                            {instance.enabled ? '在线' : '离线'}
                          </Badge>
                        </td>
                        <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                          {instance.ephemeral ? '临时' : '持久化'}
                        </td>
                        <td className="px-4 py-3">
                          <AppTooltip label={metadata} wrap className="block">
                            <span className="mono mx-auto block max-w-[280px] truncate text-xs text-[var(--ns-text)]">
                              {metadata}
                            </span>
                          </AppTooltip>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            <Pagination
              page={page}
              pageSize={pageSize}
              total={filtered.length}
              onPageChange={setPage}
              onPageSizeChange={size => {
                setPageSize(size);
                setPage(1);
              }}
            />
          </>
        )}
      </Card>

      <InstanceActionDialog
        open={action !== null}
        action={action}
        environmentName={environment?.name}
        instances={selectedInstances}
        targets={targets.data ?? []}
        nginxTargetIds={nginxTargetIds}
        note={note}
        batchPlanSummary={batchPlanSummary}
        pending={createOperation.isPending}
        onOpenChange={open => !open && setAction(null)}
        onNginxTargetsChange={setNginxTargetIds}
        onNoteChange={setNote}
        onConfirm={() => {
          if (action) createOperation.mutate(action);
        }}
      />

      <ExportDialog
        open={exportOpen}
        onOpenChange={setExportOpen}
        title="实例管理"
        description={`将当前筛选后的 ${filtered.length} 条实例进行导出`}
        filenamePrefix="实例管理"
        items={sortedRows}
        columns={instanceExportColumns}
        successText={`已导出 ${sortedRows.length} 条实例`}
        onExported={async count => {
          await api.post('/api/audit', {
            module: 'instances',
            action: '导出实例服务',
            target: environment?.name ?? '',
            detail: `环境 ${environment?.name ?? '-'} 的所有实例服务（${count} 条）已导出`,
          });
        }}
      />
    </div>
  );
}
