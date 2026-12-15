import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Download, Plus, Search } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Agent, type NginxChange, type NginxScan, type NginxTarget } from '@/lib/api';
import { type ExportColumn } from '@/lib/export-data';
import { nextSortState, rowNumberForDisplay, sortRows, type SortState } from '@/lib/table-sort';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Input, Select } from '@/components/ui/input';
import { Badge, Card, EmptyState, ErrorBox, PageHeader, Spinner } from '@/components/ui/primitives';
import { Pagination } from '@/components/ui/pagination';
import { defaultTablePageSize, tableEffectivePageSize } from '@/components/ui/pagination-constants';
import { SortableHeader } from '@/components/ui/sortable-header';
import { EnabledTag } from '@/components/status';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';
import { ExportDialog } from '@/components/dialogs/export-dialog';
import { NginxChangesDialog } from '@/components/dialogs/nginx-changes-dialog';
import { NginxScanDialog } from '@/components/dialogs/nginx-scan-dialog';
import {
  NginxTargetDialog,
  emptyNginxTargetForm,
  type NginxTargetForm,
} from '@/components/dialogs/nginx-target-dialog';
import { NginxTargetActions } from '@/components/nginx/target-actions';

type NginxTargetSortKey = 'index' | 'name' | 'agent' | 'remark';

const nginxTargetExportColumns: ExportColumn<NginxTarget>[] = [
  { id: 'index', header: '序号', value: (_item, index) => index + 1 },
  { id: 'name', header: '名称', value: item => item.name },
  { id: 'agent', header: 'Agent', value: item => item.agentName || `#${item.agentId}` },
  {
    id: 'agentStatus',
    header: 'Agent 状态',
    value: item => (item.agentStatus === 'online' ? '在线' : '离线'),
  },
  { id: 'confPath', header: '配置文件', value: item => item.confPath },
  { id: 'remark', header: '备注', value: item => item.remark || '-' },
  { id: 'enabled', header: '状态', value: item => (item.enabled ? '启用' : '停用') },
];

function normalizeScan(data: Partial<NginxScan> | null | undefined): NginxScan {
  return {
    locations: (data?.locations ?? []).map(location => ({
      ...location,
      addresses: location.addresses ?? [],
      proxyPasses: location.proxyPasses ?? [],
    })),
    servers: data?.servers ?? [],
    markers: data?.markers ?? [],
  };
}

function nextCopyName(source: NginxTarget, all: NginxTarget[]): string {
  const base = `${source.name} 副本`;
  const names = new Set(all.map(item => item.name));
  if (!names.has(base)) return base;
  for (let index = 2; ; index += 1) {
    const candidate = `${base} ${index}`;
    if (!names.has(candidate)) return candidate;
  }
}

export function NginxPage() {
  const queryClient = useQueryClient();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<NginxTarget | null>(null);
  const [copySource, setCopySource] = useState<NginxTarget | null>(null);
  const [deleting, setDeleting] = useState<NginxTarget | null>(null);
  const [form, setForm] = useState<NginxTargetForm>(emptyNginxTargetForm);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(defaultTablePageSize);
  const [query, setQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [sort, setSort] = useState<SortState<NginxTargetSortKey>>(null);
  const [resultTitle, setResultTitle] = useState('');
  const [resultContent, setResultContent] = useState<string | null>(null);
  const [scanTarget, setScanTarget] = useState<NginxTarget | null>(null);
  const [scan, setScan] = useState<NginxScan | null>(null);
  const [scanningId, setScanningId] = useState<number | null>(null);
  const [scanLoading, setScanLoading] = useState(false);
  const [changesTarget, setChangesTarget] = useState<NginxTarget | null>(null);
  const [changes, setChanges] = useState<NginxChange[]>([]);
  const [backupFile, setBackupFile] = useState('');
  const [exportOpen, setExportOpen] = useState(false);

  const targets = useQuery({
    queryKey: ['nginx-targets'],
    queryFn: () => api.get<NginxTarget[]>('/api/nginx-targets'),
  });
  const agents = useQuery({
    queryKey: ['agents'],
    queryFn: () => api.get<Agent[]>('/api/agents'),
  });

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (editing) return api.put<NginxTarget>(`/api/nginx-targets/${editing.id}`, form);
      return api.post<NginxTarget>('/api/nginx-targets', form);
    },
    onSuccess: () => {
      toast.success(
        `目标 ${editing?.name ?? form.name} ${editing ? '已更新' : copySource ? '已复制' : '已创建'}`
      );
      setDialogOpen(false);
      setEditing(null);
      setCopySource(null);
      void queryClient.invalidateQueries({ queryKey: ['nginx-targets'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const toggleMutation = useMutation({
    mutationFn: (target: NginxTarget) =>
      api.put<NginxTarget>(`/api/nginx-targets/${target.id}`, {
        name: target.name,
        agentId: target.agentId,
        confPath: target.confPath,
        enabled: !target.enabled,
        remark: target.remark,
      }),
    onSuccess: (_result, target) => {
      toast.success(`目标 ${target.name} ${target.enabled ? '已停用' : '已启用'}`);
      void queryClient.invalidateQueries({ queryKey: ['nginx-targets'] });
    },
    onError: (error, target) =>
      toast.error(
        `目标 ${target.name} ${target.enabled ? '停用' : '启用'}失败：${(error as Error).message}`
      ),
  });

  const deleteMutation = useMutation({
    mutationFn: (target: NginxTarget) => api.del(`/api/nginx-targets/${target.id}`),
    onSuccess: (_result, target) => {
      toast.success(`目标 ${target.name} 已删除`);
      setDeleting(null);
      void queryClient.invalidateQueries({ queryKey: ['nginx-targets'] });
      void queryClient.invalidateQueries({ queryKey: ['environments'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const taskMutation = useMutation({
    mutationFn: async ({
      id,
      task,
    }: {
      id: number;
      task: 'probe' | 'test' | 'reload';
      failurePrefix?: string;
    }) => {
      const data = await api.post<unknown>(`/api/nginx-targets/${id}/${task}`);
      return { task, data };
    },
    onSuccess: result => {
      setResultTitle(
        result.task === 'probe' ? '探测结果' : result.task === 'test' ? '校验结果' : '重载结果'
      );
      let data = result.data;
      if (result.task === 'reload' && data && typeof data === 'object') {
        const payload = data as { output?: unknown };
        if (typeof payload.output === 'string' && payload.output.trim() === '') {
          data = { ...payload, output: 'success' };
        }
      }
      setResultContent(JSON.stringify(data, null, 2));
    },
    onError: (error, variables) =>
      toast.error(`${variables.failurePrefix ?? ''}${(error as Error).message}`),
  });

  const changesQuery = useMutation({
    mutationFn: (id: number) => api.get<NginxChange[]>(`/api/nginx-targets/${id}/changes?active=1`),
    onSuccess: data => {
      if (!Array.isArray(data)) {
        toast.error('变更记录返回格式异常');
        setChanges([]);
        return;
      }
      setChanges(data);
    },
    onError: error => toast.error((error as Error).message),
  });

  const syncChanges = useMutation({
    mutationFn: (id: number) =>
      api.post<{ reconciled: number; markers: number }>(`/api/nginx-targets/${id}/changes/sync`),
  });

  const reconcileChanges = async (target: NginxTarget, notify: boolean) => {
    try {
      const result = await syncChanges.mutateAsync(target.id);
      await changesQuery.mutateAsync(target.id);
      if (notify) {
        toast.success(
          result.reconciled > 0
            ? `已校准，清理 ${result.reconciled} 条失效注释记录`
            : '变更记录已校准'
        );
      }
    } catch (error) {
      toast.error(`校准失败：${(error as Error).message}`);
      await changesQuery.mutateAsync(target.id).catch(() => undefined);
    }
  };

  const restoreMutation = useMutation({
    mutationFn: ({ id, address, backup }: { id: number; address?: string; backup?: string }) =>
      api.post(`/api/nginx-targets/${id}/restore`, {
        address: address ?? '',
        backupFile: backup ?? '',
      }),
    onSuccess: (_result, variables) => {
      toast.success(variables.address ? '恢复成功' : '从备份文件恢复成功');
      setBackupFile('');
      if (changesTarget) changesQuery.mutate(changesTarget.id);
      void queryClient.invalidateQueries({ queryKey: ['nginx-targets'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const openCreate = () => {
    setEditing(null);
    setCopySource(null);
    setForm({
      ...emptyNginxTargetForm,
      agentId: agents.data?.find(item => item.online)?.id ?? 0,
    });
    setDialogOpen(true);
  };

  const openEdit = (target: NginxTarget) => {
    setEditing(target);
    setCopySource(null);
    setForm({
      name: target.name,
      agentId: target.agentId,
      confPath: target.confPath,
      enabled: target.enabled,
      remark: target.remark,
    });
    setDialogOpen(true);
  };

  const openCopy = (target: NginxTarget) => {
    setEditing(null);
    setCopySource(target);
    setForm({
      name: nextCopyName(target, targets.data ?? []),
      agentId: target.agentId,
      confPath: target.confPath,
      enabled: false,
      remark: target.remark,
    });
    setDialogOpen(true);
  };

  const closeDialog = () => {
    setDialogOpen(false);
    setEditing(null);
    setCopySource(null);
  };

  const ensureAgentOnline = async (target: NginxTarget, failurePrefix = '') => {
    const result = await agents.refetch();
    const list = result.data ?? agents.data ?? [];
    const agent = list.find(item => item.id === target.agentId);
    const online = agent ? agent.online : target.agentStatus === 'online';
    if (online) return true;
    toast.error(
      `${failurePrefix}Agent ${agent?.hostname || target.agentName || `#${target.agentId}`} 不在线`
    );
    return false;
  };

  const runTask = async (
    target: NginxTarget,
    task: 'probe' | 'test' | 'reload',
    failurePrefix = ''
  ) => {
    if (!(await ensureAgentOnline(target, failurePrefix))) return;
    taskMutation.mutate({ id: target.id, task, failurePrefix });
  };

  const openScan = async (target: NginxTarget) => {
    if (!(await ensureAgentOnline(target))) return;
    setScanningId(target.id);
    try {
      const data = await api.post<Partial<NginxScan>>(`/api/nginx-targets/${target.id}/scan`);
      setScan(normalizeScan(data));
      setScanTarget(target);
    } catch (error) {
      toast.error(`解析失败：${(error as Error).message}`);
    } finally {
      setScanningId(null);
    }
  };

  const retryScan = async () => {
    if (!scanTarget) return;
    if (!(await ensureAgentOnline(scanTarget))) return;
    setScanLoading(true);
    try {
      const data = await api.post<Partial<NginxScan>>(`/api/nginx-targets/${scanTarget.id}/scan`);
      setScan(normalizeScan(data));
      toast.success('解析配置成功');
    } catch (error) {
      toast.error(`解析失败：${(error as Error).message}`);
    } finally {
      setScanLoading(false);
    }
  };

  const openChanges = async (target: NginxTarget) => {
    if (!(await ensureAgentOnline(target))) return;
    setChangesTarget(target);
    setChanges([]);
    await reconcileChanges(target, false);
  };

  const refreshChanges = () => {
    if (!changesTarget) return;
    void reconcileChanges(changesTarget, true);
  };

  const openExport = () => {
    if (rows.length === 0) {
      toast.error('没有可导出的 nginx 目标');
      return;
    }
    setExportOpen(true);
  };

  const update = <K extends keyof NginxTargetForm>(key: K, value: NginxTargetForm[K]) =>
    setForm(previous => ({ ...previous, [key]: value }));

  const rows = (targets.data ?? []).filter(target => {
    const keyword = query.trim().toLowerCase();
    if (keyword) {
      const haystack =
        `${target.name} ${target.confPath} ${target.agentName} ${target.remark}`.toLowerCase();
      if (!haystack.includes(keyword)) return false;
    }
    if (statusFilter === 'enabled' && !target.enabled) return false;
    if (statusFilter === 'disabled' && target.enabled) return false;
    return true;
  });
  const sortedRows = sortRows(rows, sort, (target, key, index) => {
    switch (key) {
      case 'index':
        return index;
      case 'name':
        return target.name;
      case 'agent':
        return target.agentName || `#${target.agentId}`;
      case 'remark':
        return target.remark;
    }
  });
  const effectivePageSize = tableEffectivePageSize(pageSize, sortedRows.length);
  const currentPage = Math.min(page, Math.max(1, Math.ceil(sortedRows.length / effectivePageSize)));
  const pagedTargets = sortedRows.slice(
    (currentPage - 1) * effectivePageSize,
    currentPage * effectivePageSize
  );

  const changeSort = (key: NginxTargetSortKey) => {
    setSort(current => nextSortState(current, key));
    setPage(1);
  };
  const indexDescending = sort?.key === 'index' && sort.direction === 'desc';

  return (
    <div className="ns-page">
      <PageHeader
        className="mb-1"
        title="Nginx 配置"
        description="通过 Agent 管理 nginx 配置文件，支持探测、解析、注释恢复与备份"
      />

      {targets.error ? <ErrorBox message={(targets.error as Error).message} /> : null}
      <Card className="ns-fill ns-data-card overflow-hidden">
        <div
          className="ns-hidden-scrollbar flex shrink-0 flex-nowrap items-center gap-3 overflow-x-auto border-b p-3"
          style={{ borderColor: 'var(--ns-border)' }}
        >
          <div className="relative min-w-56 flex-1 sm:max-w-96">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ns-text-muted)]" />
            <Input
              aria-label="搜索 nginx 目标"
              className="ns-search-input"
              value={query}
              onChange={event => {
                setQuery(event.target.value);
                setPage(1);
              }}
              placeholder="名称、Agent、配置文件、备注"
            />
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
              <Plus /> 添加目标
            </Button>
            <span className="ml-1 text-xs text-[var(--ns-text-muted)]">共 {rows.length} 个</span>
          </div>
        </div>
        {targets.isLoading ? (
          <div className="flex items-center gap-2 px-5 py-10 text-sm text-[var(--ns-text-muted)]">
            <Spinner /> 加载中
          </div>
        ) : rows.length === 0 ? (
          <EmptyState
            title={targets.data?.length ? '没有匹配的 nginx 目标' : '暂无 nginx 目标'}
            description={
              targets.data?.length
                ? '调整搜索或筛选条件'
                : '请先在 Agent 管理确认 Agent 在线，再新增目标'
            }
          />
        ) : (
          <>
            <div className="ns-table-scroll">
              <table className="ns-data-table w-full min-w-[1080px] table-fixed text-center text-sm">
                <thead className="sticky top-0 z-10 bg-[var(--ns-table-head-bg)] text-center text-xs font-semibold text-[var(--ns-text-muted)] backdrop-blur">
                  <tr>
                    <SortableHeader
                      label="序号"
                      column="index"
                      sort={sort}
                      onSort={changeSort}
                      className="w-[5%] px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="名称"
                      column="name"
                      sort={sort}
                      onSort={changeSort}
                      className="w-[12%] px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="Agent"
                      column="agent"
                      sort={sort}
                      onSort={changeSort}
                      className="w-[15%] px-4 py-3 font-semibold"
                    />
                    <th className="w-[24%] px-4 py-3 font-semibold">配置文件</th>
                    <SortableHeader
                      label="备注"
                      column="remark"
                      sort={sort}
                      onSort={changeSort}
                      className="w-[15%] px-4 py-3 font-semibold"
                    />
                    <th className="w-[8%] px-4 py-3 font-semibold">状态</th>
                    <th className="w-[21%] px-4 py-3 font-semibold">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ns-border)]">
                  {pagedTargets.map((target, index) => (
                    <tr key={target.id} className="ns-table-row-hover">
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        {rowNumberForDisplay(
                          (currentPage - 1) * effectivePageSize + index,
                          sortedRows.length,
                          indexDescending
                        )}
                      </td>
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        <AppTooltip
                          label={target.name}
                          wrap
                          wrapAlign="center"
                          maxWidth={360}
                          className="block"
                        >
                          <span className="mx-auto block max-w-[240px] truncate">
                            {target.name}
                          </span>
                        </AppTooltip>
                      </td>
                      <td className="px-4 py-3">
                        <AppTooltip label={target.agentStatus === 'online' ? '在线' : '离线'}>
                          <Badge
                            tone={target.agentStatus === 'online' ? 'green' : 'slate'}
                            className="ns-badge-agent max-w-full"
                          >
                            <span className="min-w-0 truncate">
                              {target.agentName || `#${target.agentId}`}
                            </span>
                          </Badge>
                        </AppTooltip>
                      </td>
                      <td className="px-4 py-3">
                        <AppTooltip
                          label={target.confPath}
                          wrap
                          wrapAlign="center"
                          className="block"
                        >
                          <span className="mono mx-auto block max-w-[360px] truncate text-sm text-[var(--ns-text)]">
                            {target.confPath}
                          </span>
                        </AppTooltip>
                      </td>
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        <AppTooltip
                          label={target.remark}
                          wrap
                          wrapAlign="center"
                          maxWidth={360}
                          className="block"
                        >
                          <span className="mx-auto block max-w-[240px] truncate">
                            {target.remark || '-'}
                          </span>
                        </AppTooltip>
                      </td>
                      <td className="px-4 py-3">
                        <EnabledTag enabled={target.enabled} />
                      </td>
                      <td className="px-4 py-3">
                        <NginxTargetActions
                          target={target}
                          scanning={scanningId === target.id}
                          toggling={toggleMutation.isPending}
                          onEdit={() => openEdit(target)}
                          onCopy={() => openCopy(target)}
                          onProbe={() => void runTask(target, 'probe', '探测失败：')}
                          onScan={() => void openScan(target)}
                          onChanges={() => void openChanges(target)}
                          onToggle={() => toggleMutation.mutate(target)}
                          onDelete={() => setDeleting(target)}
                        />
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

      <NginxTargetDialog
        open={dialogOpen}
        editing={editing}
        copySource={copySource}
        form={form}
        agents={agents.data ?? []}
        saving={saveMutation.isPending}
        onOpenChange={open => (open ? setDialogOpen(true) : closeDialog())}
        onChange={update}
        onSave={() => saveMutation.mutate()}
      />

      <Dialog open={resultContent !== null} onOpenChange={open => !open && setResultContent(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{resultTitle}</DialogTitle>
          </DialogHeader>
          <DialogBody>
            <pre className="mono ns-scroll-visible max-h-[60vh] overflow-auto rounded-lg bg-slate-950 p-4 text-xs text-slate-300">
              {resultContent}
            </pre>
          </DialogBody>
          <DialogFooter>
            <Button onClick={() => setResultContent(null)}>关闭</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <NginxScanDialog
        open={scanTarget !== null}
        target={scanTarget}
        scan={scan}
        loading={scanLoading}
        onOpenChange={open => {
          if (!open) {
            setScanTarget(null);
            setScan(null);
          }
        }}
        onRetry={() => void retryScan()}
      />

      <NginxChangesDialog
        target={changesTarget}
        changes={changes}
        backupFile={backupFile}
        onBackupFileChange={setBackupFile}
        onClose={() => {
          setChangesTarget(null);
          setChanges([]);
          setBackupFile('');
        }}
        onTest={() => changesTarget && taskMutation.mutate({ id: changesTarget.id, task: 'test' })}
        onReload={() =>
          changesTarget && taskMutation.mutate({ id: changesTarget.id, task: 'reload' })
        }
        onRefresh={refreshChanges}
        onRestore={address =>
          changesTarget && restoreMutation.mutate({ id: changesTarget.id, address })
        }
        onRestoreBackup={backup =>
          changesTarget && restoreMutation.mutate({ id: changesTarget.id, backup })
        }
      />

      <ConfirmDialog
        open={Boolean(deleting)}
        title="删除 nginx 目标"
        description="删除后不可恢复，绑定环境将失去 nginx 联动"
        detail={`确认删除 nginx 目标「${deleting?.name ?? ''}」吗？`}
        busy={deleteMutation.isPending}
        onOpenChange={open => !open && setDeleting(null)}
        onConfirm={() => deleting && deleteMutation.mutate(deleting)}
      />

      <ExportDialog
        open={exportOpen}
        onOpenChange={setExportOpen}
        title="Nginx 配置"
        description={`将当前筛选后的 ${sortedRows.length} 条 nginx 目标进行导出`}
        filenamePrefix="Nginx 配置"
        items={sortedRows}
        columns={nginxTargetExportColumns}
        successText={`已导出 ${sortedRows.length} 条 nginx 目标`}
        onExported={async count => {
          await api.post('/api/audit', {
            module: 'nginx',
            action: '导出 nginx 目标',
            target: `${count} 条`,
            detail: '所有 nginx 目标配置已导出',
          });
        }}
      />
    </div>
  );
}
