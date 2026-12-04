import { useState, type ReactNode } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Download,
  FileSearch,
  Pencil,
  Plus,
  RefreshCcw,
  RotateCcw,
  Search,
  Trash2,
  Wrench,
} from 'lucide-react';
import { toast } from 'sonner';
import { api, type Agent, type NginxChange, type NginxScan, type NginxTarget } from '@/lib/api';
import { formatTime } from '@/lib/utils';
import { type ExportColumn } from '@/lib/export-data';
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
import { Input, Select, Textarea } from '@/components/ui/input';
import {
  Badge,
  Card,
  EmptyState,
  ErrorBox,
  PageHeader,
  Spinner,
  Switch,
} from '@/components/ui/primitives';
import { Pagination } from '@/components/ui/pagination';
import { defaultTablePageSize, tableEffectivePageSize } from '@/components/ui/pagination-constants';
import { EnabledTag } from '@/components/status';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';
import { ExportDialog } from '@/components/dialogs/export-dialog';
import { NginxScanDialog } from '@/components/dialogs/nginx-scan-dialog';

type TargetForm = {
  name: string;
  agentId: number;
  confPath: string;
  enabled: boolean;
  remark: string;
};

const emptyForm: TargetForm = {
  name: '',
  agentId: 0,
  confPath: '',
  enabled: true,
  remark: '',
};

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

export function NginxPage() {
  const queryClient = useQueryClient();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<NginxTarget | null>(null);
  const [deleting, setDeleting] = useState<NginxTarget | null>(null);
  const [form, setForm] = useState<TargetForm>(emptyForm);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(defaultTablePageSize);
  const [query, setQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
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
      toast.success(`目标 ${editing?.name ?? form.name} ${editing ? '已更新' : '已创建'}`);
      setDialogOpen(false);
      setEditing(null);
      void queryClient.invalidateQueries({ queryKey: ['nginx-targets'] });
    },
    onError: error => toast.error((error as Error).message),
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
    setForm({
      ...emptyForm,
      agentId: agents.data?.find(item => item.online)?.id ?? 0,
    });
    setDialogOpen(true);
  };

  const openEdit = (target: NginxTarget) => {
    setEditing(target);
    setForm({
      name: target.name,
      agentId: target.agentId,
      confPath: target.confPath,
      enabled: target.enabled,
      remark: target.remark,
    });
    setDialogOpen(true);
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
    changesQuery.mutate(target.id);
  };

  const refreshChanges = () => {
    if (!changesTarget) return;
    changesQuery.mutate(changesTarget.id, {
      onSuccess: data => {
        if (Array.isArray(data)) toast.success('变更记录已刷新');
      },
    });
  };

  const openExport = () => {
    if (rows.length === 0) {
      toast.error('没有可导出的 nginx 目标');
      return;
    }
    setExportOpen(true);
  };

  const update = <K extends keyof TargetForm>(key: K, value: TargetForm[K]) =>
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
  const effectivePageSize = tableEffectivePageSize(pageSize, rows.length);
  const currentPage = Math.min(page, Math.max(1, Math.ceil(rows.length / effectivePageSize)));
  const pagedTargets = rows.slice(
    (currentPage - 1) * effectivePageSize,
    currentPage * effectivePageSize
  );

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
                    <th className="w-[5%] px-4 py-3 font-semibold">序号</th>
                    <th className="w-[12%] px-4 py-3 font-semibold">名称</th>
                    <th className="w-[15%] px-4 py-3 font-semibold">Agent</th>
                    <th className="w-[25%] px-4 py-3 font-semibold">配置文件</th>
                    <th className="w-[16%] px-4 py-3 font-semibold">备注</th>
                    <th className="w-[8%] px-4 py-3 font-semibold">状态</th>
                    <th className="w-[19%] px-4 py-3 font-semibold">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ns-border)]">
                  {pagedTargets.map((target, index) => (
                    <tr key={target.id} className="ns-table-row-hover">
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        {(currentPage - 1) * effectivePageSize + index + 1}
                      </td>
                      <td className="whitespace-nowrap px-4 py-3 text-[var(--ns-text-muted)]">
                        {target.name}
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
                        <AppTooltip label={target.remark} wrap wrapAlign="center" className="block">
                          <span className="mx-auto block max-w-[240px] truncate">
                            {target.remark || '-'}
                          </span>
                        </AppTooltip>
                      </td>
                      <td className="px-4 py-3">
                        <EnabledTag enabled={target.enabled} />
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center justify-center gap-1.5">
                          <AppTooltip label="编辑">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="编辑"
                              className="ns-row-action ns-row-action-edit"
                              onClick={() => openEdit(target)}
                            >
                              <Pencil />
                            </Button>
                          </AppTooltip>
                          <AppTooltip label="探测">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="探测"
                              className="ns-row-action ns-row-action-test"
                              onClick={() => void runTask(target, 'probe', '探测失败：')}
                            >
                              <Wrench />
                            </Button>
                          </AppTooltip>
                          <AppTooltip label="解析">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="解析"
                              className="ns-row-action ns-row-action-copy"
                              onClick={() => void openScan(target)}
                              disabled={scanningId === target.id}
                            >
                              {scanningId === target.id ? <Spinner /> : <FileSearch />}
                            </Button>
                          </AppTooltip>
                          <AppTooltip label="变更">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="变更"
                              className="ns-row-action ns-row-action-warning"
                              onClick={() => void openChanges(target)}
                            >
                              <RefreshCcw />
                            </Button>
                          </AppTooltip>
                          <AppTooltip label="删除">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="删除"
                              className="ns-row-action ns-row-action-delete"
                              onClick={() => setDeleting(target)}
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

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-w-3xl">
          <div
            className="flex items-center gap-2 border-b px-6 py-4 pr-16"
            style={{ borderColor: 'var(--ns-border)' }}
          >
            {editing ? (
              <Pencil size={18} className="text-[var(--ns-accent-strong)]" aria-hidden="true" />
            ) : (
              <Plus size={18} className="text-[var(--ns-accent-strong)]" aria-hidden="true" />
            )}
            <DialogTitle>{editing ? '编辑 nginx 目标' : '新增 nginx 目标'}</DialogTitle>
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
                {agents.data?.length ? (
                  agents.data.map(agent => (
                    <option key={agent.id} value={agent.id}>
                      {agent.hostname} · {agent.ip} · {agent.online ? '在线' : '离线'}
                    </option>
                  ))
                ) : (
                  <option value="__none__" disabled>
                    暂无 Agent 主机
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
            <Button variant="outline" onClick={() => setDialogOpen(false)}>
              取消
            </Button>
            <Button onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending}>
              {saveMutation.isPending ? <Spinner /> : null}
              保存
            </Button>
          </div>
        </DialogContent>
      </Dialog>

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

      <Dialog
        open={changesTarget !== null}
        onOpenChange={open => {
          if (!open) {
            setChangesTarget(null);
            setChanges([]);
            setBackupFile('');
          }
        }}
      >
        <DialogContent wide>
          <DialogHeader>
            <DialogTitle>nginx 变更 · {changesTarget?.name}</DialogTitle>
            <DialogDescription>按地址恢复注释，或从备份文件整体恢复</DialogDescription>
          </DialogHeader>
          <DialogBody className="space-y-4">
            <div className="flex flex-wrap items-center gap-2">
              <Button
                variant="ghost"
                size="sm"
                className="ns-row-action ns-row-action-edit ns-row-action-text"
                onClick={() =>
                  changesTarget && taskMutation.mutate({ id: changesTarget.id, task: 'test' })
                }
              >
                校验文件
              </Button>
              <Button
                variant="ghost"
                size="sm"
                className="ns-row-action ns-row-action-success ns-row-action-text"
                onClick={() =>
                  changesTarget && taskMutation.mutate({ id: changesTarget.id, task: 'reload' })
                }
              >
                重新加载
              </Button>
              <Button
                variant="ghost"
                size="sm"
                className="ns-row-action ns-row-action-warning ns-row-action-text ml-auto"
                onClick={refreshChanges}
              >
                <RefreshCcw /> 刷新
              </Button>
            </div>
            <div className="overflow-hidden rounded-lg border border-[var(--ns-border)]">
              <div className="bg-[var(--ns-table-head-bg)] pr-2.5">
                <table className="ns-data-table w-full table-fixed text-center text-sm">
                  <colgroup>
                    <col className="w-[28%]" />
                    <col className="w-[16%]" />
                    <col className="w-[14%]" />
                    <col className="w-[24%]" />
                    <col className="w-[18%]" />
                  </colgroup>
                  <thead className="text-center text-xs font-semibold text-[var(--ns-text-muted)]">
                    <tr>
                      <th className="px-4 py-3 font-semibold">地址</th>
                      <th className="px-4 py-3 font-semibold">类型</th>
                      <th className="px-4 py-3 font-semibold">行号</th>
                      <th className="px-4 py-3 font-semibold">时间</th>
                      <th className="px-4 py-3 font-semibold">操作</th>
                    </tr>
                  </thead>
                </table>
              </div>
              <div className="ns-scroll-visible max-h-60 overflow-y-auto [scrollbar-gutter:stable]">
                <table className="ns-data-table w-full table-fixed text-center text-sm">
                  <colgroup>
                    <col className="w-[28%]" />
                    <col className="w-[16%]" />
                    <col className="w-[14%]" />
                    <col className="w-[24%]" />
                    <col className="w-[18%]" />
                  </colgroup>
                  <tbody className="divide-y divide-[var(--ns-border)]">
                    {changes.map(change => (
                      <tr key={change.id} className="ns-table-row-hover">
                        <td className="mono px-4 py-3 text-sm text-[var(--ns-text)]">
                          <span className="mx-auto block max-w-full truncate">
                            {change.address}
                          </span>
                        </td>
                        <td className="px-4 py-3 text-[var(--ns-text-muted)]">{change.kind}</td>
                        <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                          {change.lineStart}-{change.lineEnd}
                        </td>
                        <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                          {formatTime(change.createdAt)}
                        </td>
                        <td className="px-4 py-3">
                          {change.state === 'disabled' ? (
                            <Button
                              variant="ghost"
                              size="sm"
                              className="ns-row-action ns-row-action-edit ns-row-action-text"
                              onClick={() =>
                                changesTarget &&
                                restoreMutation.mutate({
                                  id: changesTarget.id,
                                  address: change.address,
                                })
                              }
                            >
                              <RotateCcw /> 恢复
                            </Button>
                          ) : (
                            <Badge tone="green">已恢复</Badge>
                          )}
                        </td>
                      </tr>
                    ))}
                    {changes.length === 0 ? (
                      <tr>
                        <td
                          colSpan={5}
                          className="px-4 py-6 text-center text-sm text-[var(--ns-text-muted)]"
                        >
                          没有未恢复的注释
                        </td>
                      </tr>
                    ) : null}
                  </tbody>
                </table>
              </div>
            </div>
            <div className="rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)] p-3">
              <p className="mb-2 text-sm font-medium text-[var(--ns-text)]">从备份恢复</p>
              <div className="flex gap-2">
                <Input
                  value={backupFile}
                  onChange={event => setBackupFile(event.target.value)}
                  placeholder="/path/site.conf.nacos-switch.bak.20260101-120000.000000000"
                />
                <Button
                  variant="danger"
                  onClick={() =>
                    changesTarget &&
                    backupFile.trim() &&
                    restoreMutation.mutate({ id: changesTarget.id, backup: backupFile.trim() })
                  }
                  disabled={!backupFile.trim()}
                >
                  恢复备份
                </Button>
              </div>
            </div>
          </DialogBody>
          <DialogFooter>
            <Button onClick={() => setChangesTarget(null)}>关闭</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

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
        description={`将当前筛选后的 ${rows.length} 条 nginx 目标进行导出`}
        filenamePrefix="Nginx配置"
        items={rows}
        columns={nginxTargetExportColumns}
        successText={`已导出 ${rows.length} 条 nginx 目标`}
      />
    </div>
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
