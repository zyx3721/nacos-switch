import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Search } from 'lucide-react';
import { api, type Agent, type AgentTask } from '@/lib/api';
import { formatTime } from '@/lib/utils';
import { Badge, ErrorBox, Spinner } from '@/components/ui/primitives';
import { Button } from '@/components/ui/button';
import { Input, Select } from '@/components/ui/input';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { AppTooltip } from '@/components/feedback/app-tooltip';

type StatusTone = 'green' | 'red' | 'yellow' | 'slate';

const taskTypeLabels: Record<string, string> = {
  probe: '探测',
  scan: '解析',
  disable: '下线',
  enable: '上线',
  list_changes: '变更查询',
  restore_backup: '恢复备份',
  test: '校验',
  reload: '重载',
  update: '更新',
  log_check: '日志检查',
};

const statusMeta: Record<string, { label: string; tone: StatusTone }> = {
  success: { label: '成功', tone: 'green' },
  failed: { label: '失败', tone: 'red' },
  running: { label: '执行中', tone: 'yellow' },
  pending: { label: '待执行', tone: 'slate' },
};

const statusOptions = ['success', 'failed', 'running', 'pending'];

const typeOptions = [
  'probe',
  'scan',
  'disable',
  'enable',
  'list_changes',
  'restore_backup',
  'test',
  'reload',
  'update',
  'log_check',
];

function typeLabel(value: string) {
  return taskTypeLabels[value] ?? value;
}

function taskValue(task: AgentTask) {
  const raw = task.error || task.result || '';
  if (!raw || task.type !== 'reload') return raw;
  try {
    const parsed = JSON.parse(raw) as { output?: unknown };
    if (typeof parsed.output === 'string' && parsed.output.trim() === '') {
      return JSON.stringify({ ...parsed, output: 'success' });
    }
  } catch {
    return raw;
  }
  return raw;
}

function prettyTaskValue(task: AgentTask) {
  const value = taskValue(task);
  if (!value) return '-';
  try {
    return JSON.stringify(JSON.parse(value), null, 2);
  } catch {
    return value;
  }
}

export function AgentTaskDialog({
  agentId,
  onClose,
}: {
  agentId: number | null;
  onClose: () => void;
}) {
  const [keyword, setKeyword] = useState('');
  const [typeFilter, setTypeFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [activeTask, setActiveTask] = useState<AgentTask | null>(null);

  const detail = useQuery({
    queryKey: ['agent', agentId],
    queryFn: () => api.get<{ agent: Agent; tasks: AgentTask[] }>(`/api/agents/${agentId}`),
    enabled: agentId !== null,
    refetchInterval: 5000,
  });

  const tasks = detail.data?.tasks ?? [];
  const filtered = useMemo(() => {
    const query = keyword.trim().toLowerCase();
    return tasks.filter(task => {
      if (typeFilter && task.type !== typeFilter) return false;
      if (statusFilter && task.status !== statusFilter) return false;
      if (query && !taskValue(task).toLowerCase().includes(query)) return false;
      return true;
    });
  }, [tasks, keyword, typeFilter, statusFilter]);

  const close = (open: boolean) => {
    if (!open) onClose();
  };

  return (
    <>
      <Dialog open={agentId !== null} onOpenChange={close}>
        <DialogContent wide className="h-[80vh]">
          <DialogHeader>
            <DialogTitle>
              Agent 任务 · {detail.data?.agent.hostname ?? (agentId ? `#${agentId}` : '')}
            </DialogTitle>
            <DialogDescription>
              展示最近 50 条任务；nginx 操作产生的任务也会记录在这里。
            </DialogDescription>
          </DialogHeader>
          <DialogBody className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden">
            <div className="flex flex-wrap items-center gap-2">
              <div className="relative min-w-56 flex-1 sm:max-w-96">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ns-text-muted)]" />
                <Input
                  aria-label="搜索结果内容"
                  className="ns-search-input"
                  value={keyword}
                  onChange={event => setKeyword(event.target.value)}
                  placeholder="搜索结果内容"
                />
              </div>
              <div className="w-32 shrink-0">
                <Select
                  aria-label="任务类型"
                  placeholder="类型"
                  value={typeFilter}
                  clearable
                  viewportClassName="ns-select-scrollbar max-h-52 overflow-y-auto overscroll-contain"
                  onChange={event => setTypeFilter(event.target.value)}
                >
                  {typeOptions.map(item => (
                    <option key={item} value={item}>
                      {typeLabel(item)}
                    </option>
                  ))}
                </Select>
              </div>
              <div className="w-32 shrink-0">
                <Select
                  aria-label="任务状态"
                  placeholder="状态"
                  value={statusFilter}
                  clearable
                  onChange={event => setStatusFilter(event.target.value)}
                >
                  {statusOptions.map(item => (
                    <option key={item} value={item}>
                      {statusMeta[item]?.label ?? item}
                    </option>
                  ))}
                </Select>
              </div>
              <span className="ml-auto shrink-0 text-xs text-[var(--ns-text-muted)]">
                共 {filtered.length} 条
              </span>
            </div>

            {detail.error ? <ErrorBox message={(detail.error as Error).message} /> : null}

            {detail.isLoading ? (
              <div className="flex items-center gap-2 py-6 text-sm text-[var(--ns-text-muted)]">
                <Spinner /> 加载中
              </div>
            ) : (
              <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-lg border border-[var(--ns-border)]">
                <div className="bg-[var(--ns-table-head-bg)] pr-2.5">
                  <table className="ns-data-table w-full table-fixed text-center text-xs text-[var(--ns-text-muted)]">
                    <colgroup>
                      <col className="w-[22%]" />
                      <col className="w-[12%]" />
                      <col className="w-[12%]" />
                      <col className="w-[54%]" />
                    </colgroup>
                    <thead>
                      <tr>
                        <th className="px-3 py-2">时间</th>
                        <th className="px-3 py-2">类型</th>
                        <th className="px-3 py-2">状态</th>
                        <th className="px-3 py-2">结果 / 错误</th>
                      </tr>
                    </thead>
                  </table>
                </div>
                <div className="ns-scroll-visible min-h-0 flex-1 overflow-y-auto overscroll-contain [scrollbar-gutter:stable]">
                  <table className="ns-data-table w-full table-fixed text-center text-xs">
                    <colgroup>
                      <col className="w-[22%]" />
                      <col className="w-[12%]" />
                      <col className="w-[12%]" />
                      <col className="w-[54%]" />
                    </colgroup>
                    <tbody className="divide-y divide-[var(--ns-border)]">
                      {filtered.map(task => {
                        const meta: { label: string; tone: StatusTone } = statusMeta[
                          task.status
                        ] ?? {
                          label: task.status,
                          tone: 'slate',
                        };
                        const value = taskValue(task) || '-';
                        return (
                          <tr key={task.id}>
                            <td className="whitespace-nowrap px-3 py-2 text-[var(--ns-text-muted)]">
                              {formatTime(task.createdAt)}
                            </td>
                            <td className="px-3 py-2 text-[var(--ns-text)]">
                              {typeLabel(task.type)}
                            </td>
                            <td className="px-3 py-2">
                              <Badge tone={meta.tone}>{meta.label}</Badge>
                            </td>
                            <td className="mono px-3 py-2 text-[var(--ns-text-muted)]">
                              <button
                                type="button"
                                aria-label="查看任务详情"
                                className="block w-full cursor-pointer"
                                onClick={() => setActiveTask(task)}
                              >
                                <AppTooltip
                                  label={value}
                                  wrap
                                  wrapAlign="center"
                                  alignText="center"
                                  maxWidth={520}
                                  maxHeight={260}
                                  disabled={activeTask !== null}
                                  className="block"
                                >
                                  <span className="mx-auto block max-w-[420px] truncate">
                                    {value}
                                  </span>
                                </AppTooltip>
                              </button>
                            </td>
                          </tr>
                        );
                      })}
                      {filtered.length === 0 ? (
                        <tr>
                          <td
                            colSpan={4}
                            className="px-3 py-6 text-center text-[var(--ns-text-muted)]"
                          >
                            {tasks.length === 0 ? '暂无任务' : '没有匹配的任务'}
                          </td>
                        </tr>
                      ) : null}
                    </tbody>
                  </table>
                </div>
              </div>
            )}
          </DialogBody>
          <DialogFooter>
            <Button onClick={onClose}>关闭</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={activeTask !== null} onOpenChange={open => !open && setActiveTask(null)}>
        <DialogContent wide>
          <DialogHeader>
            <DialogTitle>任务结果 · {activeTask ? typeLabel(activeTask.type) : ''}</DialogTitle>
            <DialogDescription>
              {formatTime(activeTask?.createdAt)} ·{' '}
              {statusMeta[activeTask?.status ?? '']?.label ?? activeTask?.status ?? '-'}
            </DialogDescription>
          </DialogHeader>
          <DialogBody>
            <pre className="mono ns-scroll-visible max-h-[56vh] overflow-auto whitespace-pre-wrap break-all rounded-lg bg-slate-950 p-4 text-xs leading-5 text-slate-300">
              {activeTask ? prettyTaskValue(activeTask) : '-'}
            </pre>
          </DialogBody>
          <DialogFooter>
            <Button onClick={() => setActiveTask(null)}>关闭</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
