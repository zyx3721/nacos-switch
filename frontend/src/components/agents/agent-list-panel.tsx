import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { CheckCircle2, Eye, Search, Trash2, Upload, XCircle } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Agent } from '@/lib/api';
import { agentHasRole, agentRoles } from '@/lib/agent-role';
import { formatTime } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Input, Select } from '@/components/ui/input';
import { Card, EmptyState, ErrorBox, Spinner } from '@/components/ui/primitives';
import { Pagination } from '@/components/ui/pagination';
import { defaultTablePageSize, tableEffectivePageSize } from '@/components/ui/pagination-constants';
import { AgentStatusBadge, EnabledTag } from '@/components/status';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { AgentUpdateDialog } from '@/components/agents/agent-update-dialog';
import { AgentTaskDialog } from '@/components/agents/agent-task-dialog';
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';

function agentLogConfigured(agent: Agent): boolean {
  return (
    Boolean(agent.serviceLogs && Object.keys(agent.serviceLogs).length > 0) ||
    Boolean(agent.logPaths?.length)
  );
}

function agentLogLabel(agent: Agent): string {
  const entries = agent.serviceLogs ? Object.entries(agent.serviceLogs) : [];
  if (entries.length > 0) {
    return entries.map(([service, path]) => `${service}: ${path}`).join('\n');
  }
  return (agent.logPaths ?? []).join('\n');
}

export function AgentListPanel() {
  const queryClient = useQueryClient();
  const [detailId, setDetailId] = useState<number | null>(null);
  const [updateAgent, setUpdateAgent] = useState<Agent | null>(null);
  const [deleting, setDeleting] = useState<Agent | null>(null);
  const [query, setQuery] = useState('');
  const [roleFilter, setRoleFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [autoUpdateFilter, setAutoUpdateFilter] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(defaultTablePageSize);

  const agents = useQuery({
    queryKey: ['agents'],
    queryFn: () => api.get<Agent[]>('/api/agents'),
    refetchInterval: 15000,
  });

  const autoUpdateMutation = useMutation({
    mutationFn: ({ id, enabled }: { id: number; hostname: string; enabled: boolean }) =>
      api.put(`/api/agents/${id}`, { autoUpdate: enabled }),
    onSuccess: (_result, variables) => {
      toast.success(`${variables.hostname} 自动更新${variables.enabled ? '已启用' : '已停用'}`);
      void queryClient.invalidateQueries({ queryKey: ['agents'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const deleteMutation = useMutation({
    mutationFn: (agent: Agent) => api.del(`/api/agents/${agent.id}`),
    onSuccess: (_result, agent) => {
      toast.success(`Agent 主机 ${agent.hostname || agent.ip || `#${agent.id}`} 已删除`);
      setDeleting(null);
      void queryClient.invalidateQueries({ queryKey: ['agents'] });
      void queryClient.invalidateQueries({ queryKey: ['dashboard'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const rows = useMemo(() => {
    const items = agents.data ?? [];
    const keyword = query.trim().toLowerCase();
    return items.filter(agent => {
      if (keyword) {
        const haystack =
          `${agent.hostname} ${agent.ip} ${agent.platform}/${agent.arch} ${agent.version} ${agentRoles(agent).join(' ')}`.toLowerCase();
        if (!haystack.includes(keyword)) return false;
      }
      if (roleFilter && !agentHasRole(agent, roleFilter)) return false;
      if (statusFilter === 'online' && !agent.online) return false;
      if (statusFilter === 'offline' && agent.online) return false;
      if (autoUpdateFilter === 'enabled' && !agent.autoUpdate) return false;
      if (autoUpdateFilter === 'disabled' && agent.autoUpdate) return false;
      return true;
    });
  }, [agents.data, query, roleFilter, statusFilter, autoUpdateFilter]);

  const effectivePageSize = tableEffectivePageSize(pageSize, rows.length);
  const currentPage = Math.min(page, Math.max(1, Math.ceil(rows.length / effectivePageSize)));
  const paged = rows.slice((currentPage - 1) * effectivePageSize, currentPage * effectivePageSize);

  return (
    <>
      <Card className="ns-fill ns-data-card overflow-hidden">
        <div
          className="ns-hidden-scrollbar flex shrink-0 flex-nowrap items-center gap-3 overflow-x-auto border-b p-3"
          style={{ borderColor: 'var(--ns-border)' }}
        >
          <div className="relative min-w-56 flex-1 sm:max-w-96">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ns-text-muted)]" />
            <Input
              aria-label="搜索 Agent"
              className="ns-search-input"
              value={query}
              onChange={event => {
                setQuery(event.target.value);
                setPage(1);
              }}
              placeholder="主机名、IP、平台、版本"
            />
          </div>
          <div className="w-32 shrink-0">
            <Select
              aria-label="角色"
              placeholder="角色"
              value={roleFilter}
              clearable
              onChange={event => {
                setRoleFilter(event.target.value);
                setPage(1);
              }}
            >
              <option value="nginx">nginx</option>
              <option value="service">service</option>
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
              <option value="online">在线</option>
              <option value="offline">离线</option>
            </Select>
          </div>
          <div className="w-32 shrink-0">
            <Select
              aria-label="自动更新"
              placeholder="自动更新"
              value={autoUpdateFilter}
              clearable
              onChange={event => {
                setAutoUpdateFilter(event.target.value);
                setPage(1);
              }}
            >
              <option value="enabled">启用</option>
              <option value="disabled">停用</option>
            </Select>
          </div>
          <div className="ml-auto flex shrink-0 items-center gap-2">
            <span className="text-xs text-[var(--ns-text-muted)]">共 {rows.length} 个</span>
          </div>
        </div>

        {agents.error ? (
          <div className="p-3">
            <ErrorBox message={(agents.error as Error).message} />
          </div>
        ) : null}

        {agents.isLoading ? (
          <div className="flex flex-1 items-center justify-center gap-2 px-5 py-10 text-sm text-[var(--ns-text-muted)]">
            <Spinner /> 加载 Agent
          </div>
        ) : rows.length === 0 ? (
          <EmptyState
            title={agents.data?.length ? '没有匹配的 Agent 主机' : '暂无 Agent 主机'}
            description={agents.data?.length ? '调整搜索或筛选条件' : '请先部署并启动 Agent 主机'}
          />
        ) : (
          <>
            <div className="ns-table-scroll">
              <table className="ns-data-table w-full min-w-[1180px] text-center text-sm">
                <thead className="sticky top-0 z-10 bg-[var(--ns-table-head-bg)] text-center text-xs font-semibold text-[var(--ns-text-muted)] backdrop-blur">
                  <tr>
                    <th className="w-14 px-4 py-3 font-semibold">序号</th>
                    <th className="px-4 py-3 font-semibold">主机</th>
                    <th className="px-4 py-3 font-semibold">角色</th>
                    <th className="px-4 py-3 font-semibold">IP</th>
                    <th className="px-4 py-3 font-semibold">平台</th>
                    <th className="px-4 py-3 font-semibold">版本</th>
                    <th className="px-4 py-3 font-semibold">状态</th>
                    <th className="px-4 py-3 font-semibold">最近上报</th>
                    <th className="px-4 py-3 font-semibold">自动更新</th>
                    <th className="w-[220px] px-4 py-3 font-semibold">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ns-border)]">
                  {paged.map((agent, index) => (
                    <tr key={agent.id} className="ns-table-row-hover">
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        {(currentPage - 1) * effectivePageSize + index + 1}
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-medium text-[var(--ns-text)]">
                          {agent.hostname || `#${agent.id}`}
                        </div>
                      </td>
                      <td className="px-4 py-3 text-[var(--ns-text)]">
                        <div className="flex flex-wrap items-center justify-center gap-2">
                          {agentRoles(agent).map(role =>
                            role === 'service' && agentLogConfigured(agent) ? (
                              <AppTooltip
                                key={role}
                                label={agentLogLabel(agent)}
                                wrap
                                wrapAlign="center"
                                alignText="center"
                                maxWidth={480}
                                maxHeight={240}
                                className="block"
                              >
                                <span className="cursor-help border-b border-dashed border-[var(--ns-border)] pb-0.5">
                                  {role}
                                </span>
                              </AppTooltip>
                            ) : (
                              <span key={role}>{role}</span>
                            )
                          )}
                        </div>
                      </td>
                      <td className="mono px-4 py-3 text-[var(--ns-text)]">{agent.ip || '-'}</td>
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        {agent.platform}/{agent.arch}
                      </td>
                      <td className="px-4 py-3 text-[var(--ns-text)]">
                        <div>{agent.version || '-'}</div>
                        {agent.updateAvailable ? (
                          <div className="text-xs text-[var(--ns-warning)]">
                            可更新到 {agent.latestVersion}
                          </div>
                        ) : null}
                      </td>
                      <td className="px-4 py-3">
                        <AgentStatusBadge status={agent.online ? 'online' : 'offline'} />
                      </td>
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        {formatTime(agent.lastSeenAt)}
                      </td>
                      <td className="px-4 py-3">
                        <EnabledTag enabled={agent.autoUpdate} />
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center justify-center gap-2">
                          <AppTooltip label="查看任务">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="查看任务"
                              className="ns-row-action ns-row-action-edit"
                              onClick={() => setDetailId(agent.id)}
                            >
                              <Eye />
                            </Button>
                          </AppTooltip>
                          <AppTooltip
                            label={agent.autoUpdate ? '已启用（点击停用）' : '已停用（点击启用）'}
                          >
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label={agent.autoUpdate ? '停用自动更新' : '启用自动更新'}
                              className={`ns-row-action ${
                                agent.autoUpdate ? 'ns-row-action-success' : 'ns-row-action-warning'
                              }`}
                              onClick={() =>
                                autoUpdateMutation.mutate({
                                  id: agent.id,
                                  hostname: agent.hostname || `#${agent.id}`,
                                  enabled: !agent.autoUpdate,
                                })
                              }
                              disabled={autoUpdateMutation.isPending}
                            >
                              {agent.autoUpdate ? <CheckCircle2 /> : <XCircle />}
                            </Button>
                          </AppTooltip>
                          <AppTooltip
                            label={
                              !agent.latestVersion
                                ? '请先上传二进制托管文件'
                                : !agent.online
                                  ? 'Agent 不在线'
                                  : '更新'
                            }
                          >
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="更新"
                              className="ns-row-action ns-row-action-test"
                              onClick={() => setUpdateAgent(agent)}
                              disabled={!agent.latestVersion || !agent.online}
                            >
                              <Upload />
                            </Button>
                          </AppTooltip>
                          <AppTooltip label="删除">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label={`删除 ${agent.hostname || `#${agent.id}`}`}
                              className="ns-row-action ns-row-action-delete"
                              onClick={() => setDeleting(agent)}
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

      <AgentTaskDialog agentId={detailId} onClose={() => setDetailId(null)} />

      <AgentUpdateDialog
        open={updateAgent !== null}
        agent={updateAgent}
        onOpenChange={open => !open && setUpdateAgent(null)}
        onFinished={() => void queryClient.invalidateQueries({ queryKey: ['agents'] })}
      />

      <ConfirmDialog
        open={Boolean(deleting)}
        title="删除 Agent 主机"
        description="删除后不可恢复，且不会自动停止远端 Agent 服务"
        detail={`确认删除「${deleting?.hostname || deleting?.ip || `#${deleting?.id ?? ''}`}」吗？若该主机仍在运行并继续上报，它会重新出现在列表中；仍绑定 nginx 目标的 Agent 需先解绑。`}
        busy={deleteMutation.isPending}
        onOpenChange={open => !open && setDeleting(null)}
        onConfirm={() => deleting && deleteMutation.mutate(deleting)}
      />
    </>
  );
}
