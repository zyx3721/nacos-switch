import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Copy, Pause, Play, Plus, Search, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type AgentToken } from '@/lib/api';
import { copyText } from '@/lib/clipboard';
import { nextSortState, rowNumberForDisplay, sortRows, type SortState } from '@/lib/table-sort';
import { formatTime } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Field, Input, Select } from '@/components/ui/input';
import { Badge, Card, EmptyState, ErrorBox, Spinner } from '@/components/ui/primitives';
import { Pagination } from '@/components/ui/pagination';
import { defaultTablePageSize, tableEffectivePageSize } from '@/components/ui/pagination-constants';
import { SortableHeader } from '@/components/ui/sortable-header';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';

type AgentTokenSortKey = 'index' | 'name' | 'lastSeenAt';

export function AgentTokenPanel() {
  const queryClient = useQueryClient();
  const [query, setQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [sort, setSort] = useState<SortState<AgentTokenSortKey>>(null);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(defaultTablePageSize);
  const [creating, setCreating] = useState(false);
  const [name, setName] = useState('');
  const [hostname, setHostname] = useState('');
  const [manualToken, setManualToken] = useState('');
  const [removing, setRemoving] = useState<AgentToken | null>(null);

  const tokens = useQuery({
    queryKey: ['agent-tokens'],
    queryFn: () => api.get<AgentToken[]>('/api/agent-tokens'),
  });

  const createMutation = useMutation({
    mutationFn: () =>
      api.post<AgentToken>('/api/agent-tokens', {
        name: name.trim(),
        hostname: hostname.trim(),
        token: manualToken.trim(),
      }),
    onSuccess: item => {
      toast.success(`令牌 ${item.name} 已创建，请复制并妥善保存`);
      setCreating(false);
      setName('');
      setHostname('');
      setManualToken('');
      void queryClient.invalidateQueries({ queryKey: ['agent-tokens'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const toggleMutation = useMutation({
    mutationFn: (token: AgentToken) =>
      api.put<AgentToken>(`/api/agent-tokens/${token.id}`, {
        name: token.name,
        hostname: token.hostname,
        enabled: !token.enabled,
      }),
    onSuccess: (_item, token) => {
      toast.success(`令牌 ${token.name} ${token.enabled ? '已停用' : '已启用'}`);
      void queryClient.invalidateQueries({ queryKey: ['agent-tokens'] });
    },
    onError: (error, token) =>
      toast.error(`令牌 ${token.name} 状态更新失败：${(error as Error).message}`),
  });

  const deleteMutation = useMutation({
    mutationFn: (token: AgentToken) => api.del(`/api/agent-tokens/${token.id}`),
    onSuccess: (_result, token) => {
      toast.success(`令牌 ${token.name} 已删除`);
      setRemoving(null);
      void queryClient.invalidateQueries({ queryKey: ['agent-tokens'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const rows = useMemo(() => {
    const items = tokens.data ?? [];
    const keyword = query.trim().toLowerCase();
    return items.filter(item => {
      if (keyword) {
        const haystack = `${item.name} ${item.token} ${item.hostname || '不限'}`.toLowerCase();
        if (!haystack.includes(keyword)) return false;
      }
      if (statusFilter === 'enabled' && !item.enabled) return false;
      if (statusFilter === 'disabled' && item.enabled) return false;
      return true;
    });
  }, [query, statusFilter, tokens.data]);

  const sortedRows = useMemo(
    () =>
      sortRows(rows, sort, (token, key, index) => {
        switch (key) {
          case 'index':
            return index;
          case 'name':
            return token.name;
          case 'lastSeenAt':
            return token.lastSeenAt;
        }
      }),
    [rows, sort]
  );

  const effectivePageSize = tableEffectivePageSize(pageSize, sortedRows.length);
  const currentPage = Math.min(page, Math.max(1, Math.ceil(sortedRows.length / effectivePageSize)));
  const paged = sortedRows.slice(
    (currentPage - 1) * effectivePageSize,
    currentPage * effectivePageSize
  );

  const changeSort = (key: AgentTokenSortKey) => {
    setSort(current => nextSortState(current, key));
    setPage(1);
  };
  const indexDescending = sort?.key === 'index' && sort.direction === 'desc';

  const openCreate = () => {
    setName('');
    setHostname('');
    setManualToken('');
    setCreating(true);
  };

  const create = () => {
    if (!name.trim()) {
      toast.error('令牌名称不能为空');
      return;
    }
    createMutation.mutate();
  };

  const copyToken = async (value: string) => {
    if (await copyText(value)) {
      toast.success('令牌已复制');
      return;
    }
    toast.error('复制失败，请手动选择文本');
  };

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
              aria-label="搜索令牌"
              className="ns-search-input"
              value={query}
              onChange={event => {
                setQuery(event.target.value);
                setPage(1);
              }}
              placeholder="名称、令牌、绑定主机"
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
          <div className="ml-auto flex shrink-0 items-center gap-2">
            <span className="text-xs text-[var(--ns-text-muted)]">共 {rows.length} 个</span>
            <Button onClick={openCreate}>
              <Plus /> 新建令牌
            </Button>
          </div>
        </div>

        {tokens.error ? (
          <div className="p-3">
            <ErrorBox message={(tokens.error as Error).message} />
          </div>
        ) : null}

        {tokens.isLoading ? (
          <div className="flex flex-1 items-center justify-center gap-2 px-5 py-10 text-sm text-[var(--ns-text-muted)]">
            <Spinner /> 加载令牌
          </div>
        ) : rows.length === 0 ? (
          <EmptyState
            title={tokens.data?.length ? '没有匹配的令牌' : '暂无 Agent 令牌'}
            description={tokens.data?.length ? '调整搜索或筛选条件' : '请先点击卡片右上角新建令牌'}
          />
        ) : (
          <>
            <div className="ns-table-scroll">
              <table className="ns-data-table w-full min-w-[1000px] text-center text-sm">
                <thead className="sticky top-0 z-10 bg-[var(--ns-table-head-bg)] text-center text-xs font-semibold text-[var(--ns-text-muted)] backdrop-blur">
                  <tr>
                    <SortableHeader
                      label="序号"
                      column="index"
                      sort={sort}
                      onSort={changeSort}
                      className="w-20 whitespace-nowrap px-4 py-3 font-semibold"
                    />
                    <SortableHeader
                      label="名称"
                      column="name"
                      sort={sort}
                      onSort={changeSort}
                      className="w-[200px] whitespace-nowrap px-4 py-3 font-semibold"
                    />
                    <th className="whitespace-nowrap px-4 py-3 font-semibold">令牌</th>
                    <th className="w-[200px] whitespace-nowrap px-4 py-3 font-semibold">
                      绑定主机
                    </th>
                    <SortableHeader
                      label="最后使用"
                      column="lastSeenAt"
                      sort={sort}
                      onSort={changeSort}
                      className="w-[180px] whitespace-nowrap px-4 py-3 font-semibold"
                    />
                    <th className="w-[100px] whitespace-nowrap px-4 py-3 font-semibold">状态</th>
                    <th className="w-[180px] whitespace-nowrap px-4 py-3 font-semibold">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ns-border)]">
                  {paged.map((token, index) => (
                    <tr key={token.id} className="ns-table-row-hover">
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        {rowNumberForDisplay(
                          (currentPage - 1) * effectivePageSize + index,
                          sortedRows.length,
                          indexDescending
                        )}
                      </td>
                      <td className="px-4 py-3 font-medium text-[var(--ns-text)]">{token.name}</td>
                      <td className="px-4 py-3">
                        <div className="flex items-center justify-center gap-2">
                          <code className="mono whitespace-nowrap rounded-md bg-[var(--ns-control-bg)] px-2 py-1 text-sm text-[var(--ns-text)]">
                            {token.token}
                          </code>
                          <AppTooltip label="复制令牌">
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label="复制令牌"
                              className="ns-row-action ns-row-action-edit"
                              onClick={() => void copyToken(token.token)}
                            >
                              <Copy />
                            </Button>
                          </AppTooltip>
                        </div>
                      </td>
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        {token.hostname || '不限'}
                      </td>
                      <td className="px-4 py-3 text-xs text-[var(--ns-text-muted)]">
                        {token.lastSeenAt ? formatTime(token.lastSeenAt) : '-'}
                      </td>
                      <td className="px-4 py-3">
                        <Badge tone={token.enabled ? 'green' : 'yellow'}>
                          {token.enabled ? '启用' : '停用'}
                        </Badge>
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center justify-center gap-2">
                          <Button
                            variant="ghost"
                            size="sm"
                            aria-label={token.enabled ? '停用令牌' : '启用令牌'}
                            className={`ns-row-action ns-row-action-text ${
                              token.enabled ? 'ns-row-action-warning' : 'ns-row-action-success'
                            }`}
                            disabled={toggleMutation.isPending}
                            onClick={() => toggleMutation.mutate(token)}
                          >
                            {token.enabled ? <Pause /> : <Play />}
                            {token.enabled ? '停用' : '启用'}
                          </Button>
                          <Button
                            variant="ghost"
                            size="sm"
                            aria-label="删除令牌"
                            className="ns-row-action ns-row-action-text ns-row-action-delete"
                            onClick={() => setRemoving(token)}
                          >
                            <Trash2 />
                            删除
                          </Button>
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

      <Dialog open={creating} onOpenChange={open => !open && setCreating(false)}>
        <DialogContent className="max-w-md">
          <DialogHeader className="flex items-center gap-2">
            <Plus size={18} className="text-[var(--ns-accent-strong)]" aria-hidden="true" />
            <DialogTitle>新建 Agent 令牌</DialogTitle>
          </DialogHeader>
          <DialogBody className="space-y-4">
            <Field label="令牌名称" required>
              <Input
                value={name}
                onChange={event => setName(event.target.value)}
                placeholder="如：生产环境"
              />
            </Field>
            <Field label="绑定主机（可选）">
              <Input
                value={hostname}
                onChange={event => setHostname(event.target.value)}
                placeholder="留空表示不限制"
                className="mono"
              />
            </Field>
            <Field
              label="自定义令牌（可选）"
              hint="至少 16 位，仅限字母、数字与常见符号，不允许中文和空格"
            >
              <Input
                value={manualToken}
                onChange={event => setManualToken(event.target.value)}
                placeholder="留空自动生成 48 位随机令牌"
                className="mono"
              />
            </Field>
          </DialogBody>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreating(false)}>
              取消
            </Button>
            <Button onClick={create} disabled={createMutation.isPending}>
              {createMutation.isPending ? <Spinner /> : null}
              {createMutation.isPending ? '创建中…' : '创建'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={Boolean(removing)}
        title="删除 Agent 令牌"
        description="删除后不可恢复，使用该令牌的 Agent 将立即无法上报"
        detail={`确认删除令牌「${removing?.name ?? ''}」吗？`}
        busy={deleteMutation.isPending}
        onOpenChange={open => !open && setRemoving(null)}
        onConfirm={() => removing && deleteMutation.mutate(removing)}
      />
    </>
  );
}
