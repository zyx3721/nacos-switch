import { useDeferredValue, useEffect, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { CheckCircle2, Download, Info, Search, Trash2, XCircle } from 'lucide-react';
import { toast } from 'sonner';
import { api, type AuditEntry, type AuditResponse } from '@/lib/api';
import {
  auditModuleLabel,
  auditModuleTone,
  auditResultIsFailure,
  auditResultLabel,
  auditRangeBoundary,
  emptyAuditDateRange,
  formatAuditTime,
  type AuditDateRange,
} from '@/lib/audit';
import { Button } from '@/components/ui/button';
import { Input, Select } from '@/components/ui/input';
import { Badge, Card, EmptyState, ErrorBox, PageHeader, Spinner } from '@/components/ui/primitives';
import { Pagination } from '@/components/ui/pagination';
import { defaultTablePageSize, tableEffectivePageSize } from '@/components/ui/pagination-constants';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';
import { ExportDialog } from '@/components/dialogs/export-dialog';
import type { ExportColumn } from '@/lib/export-data';
import { AuditDateRangePicker } from '@/components/audit/audit-date-range-picker';
import { AuditDetailsDialog } from '@/components/audit/audit-details-dialog';

const auditExportColumns: ExportColumn<AuditEntry>[] = [
  { id: 'time', header: '时间', value: item => formatAuditTime(item.at) },
  { id: 'module', header: '模块', value: item => auditModuleLabel(item.module) },
  { id: 'action', header: '操作', value: item => item.action || '-' },
  { id: 'target', header: '目标', value: item => item.target || '-' },
  { id: 'ip', header: '来源 IP', value: item => item.ip || '-' },
  { id: 'result', header: '结果', value: item => auditResultLabel(item.result) },
  { id: 'detail', header: '详情', value: item => item.detail || '-' },
];

type AuditQueryState = {
  search: string;
  module: string;
  result: string;
  range: AuditDateRange;
  page: number;
  pageSize: number;
};

function isoRangeBoundary(dateValue: string, timeValue: string, endOfDay: boolean) {
  const timestamp = auditRangeBoundary(dateValue, timeValue, endOfDay);
  if (timestamp === null) return '';
  return new Date(timestamp * 1000).toISOString().replace(/\.\d{3}Z$/, 'Z');
}

function buildAuditUrl(state: AuditQueryState, all = false) {
  const params = new URLSearchParams();
  const limit = all || state.pageSize === -1 ? 0 : state.pageSize;
  const offset = limit === 0 ? 0 : (state.page - 1) * state.pageSize;
  params.set('limit', String(limit));
  params.set('offset', String(offset));
  if (state.search.trim()) params.set('q', state.search.trim());
  if (state.module) params.set('module', state.module);
  if (state.result) params.set('result', state.result);
  const start = isoRangeBoundary(state.range.start, state.range.startTime, false);
  const end = isoRangeBoundary(state.range.end, state.range.endTime, true);
  if (start) params.set('start', start);
  if (end) params.set('end', end);
  return `/api/audit?${params.toString()}`;
}

async function loadAudit(state: AuditQueryState, all = false) {
  return api.get<AuditResponse>(buildAuditUrl(state, all));
}

export function AuditPage() {
  const [search, setSearch] = useState('');
  const [module, setModule] = useState('');
  const [result, setResult] = useState('');
  const [range, setRange] = useState<AuditDateRange>(emptyAuditDateRange);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(defaultTablePageSize);
  const [detailItem, setDetailItem] = useState<AuditEntry | null>(null);
  const [exportItems, setExportItems] = useState<AuditEntry[]>([]);
  const [exportOpen, setExportOpen] = useState(false);
  const [exportLoading, setExportLoading] = useState(false);
  const [clearOpen, setClearOpen] = useState(false);
  const deferredSearch = useDeferredValue(search);
  const queryState: AuditQueryState = {
    search: deferredSearch,
    module,
    result,
    range,
    page,
    pageSize,
  };

  const auditQuery = useQuery({
    queryKey: [
      'audit-logs',
      deferredSearch,
      module,
      result,
      range.start,
      range.startTime,
      range.end,
      range.endTime,
      page,
      pageSize,
    ],
    queryFn: () => loadAudit(queryState),
  });

  const items = auditQuery.data?.items ?? [];
  const total = auditQuery.data?.total ?? 0;
  const allTotal = auditQuery.data?.allTotal ?? 0;
  const effectivePageSize = tableEffectivePageSize(pageSize, total);
  const pageCount = Math.max(1, Math.ceil(total / effectivePageSize));
  const currentPage = Math.min(page, pageCount);

  useEffect(
    () => setPage(1),
    [module, pageSize, range.end, range.endTime, range.start, range.startTime, result, search]
  );
  useEffect(() => {
    if (page > pageCount) setPage(pageCount);
  }, [page, pageCount]);

  const clearMutation = useMutation({
    mutationFn: async () => {
      const all = await loadAudit(queryState, true);
      if (all.items.length === 0) throw new Error('没有可清空的审计日志');
      return api.post<{ deleted: number }>('/api/audit/clear', {
        ids: all.items.map(item => item.id),
      });
    },
    onSuccess: response => {
      setClearOpen(false);
      toast.success(`已清空 ${response.deleted} 条审计日志`);
      void auditQuery.refetch();
    },
    onError: error => toast.error((error as Error).message),
  });

  async function openExport() {
    if (total === 0) {
      toast.error('没有可导出的审计日志');
      return;
    }
    setExportLoading(true);
    try {
      const all = await loadAudit(queryState, true);
      if (all.items.length === 0) {
        toast.error('没有可导出的审计日志');
        return;
      }
      setExportItems(all.items);
      setExportOpen(true);
    } catch (error) {
      toast.error((error as Error).message);
    } finally {
      setExportLoading(false);
    }
  }

  function openClear() {
    if (total === 0) {
      toast.error('没有可清空的审计日志');
      return;
    }
    setClearOpen(true);
  }

  return (
    <div className="ns-page">
      <PageHeader
        className="mb-1"
        title="审计日志"
        description="追踪实例、环境、nginx 与 Agent 管理操作"
      />

      <Card className="ns-fill ns-data-card overflow-hidden">
        <div
          className="ns-hidden-scrollbar flex shrink-0 flex-nowrap items-center gap-3 overflow-x-auto border-b p-3"
          style={{ borderColor: 'var(--ns-border)' }}
        >
          <div className="relative min-w-56 flex-1 sm:max-w-96">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ns-text-muted)]" />
            <Input
              aria-label="搜索审计日志"
              className="ns-search-input"
              value={search}
              onChange={event => setSearch(event.target.value)}
              placeholder="搜索操作、目标、详情、IP"
            />
          </div>
          <div className="w-80 shrink-0 2xl:w-96">
            <AuditDateRangePicker value={range} onChange={setRange} />
          </div>
          <div className="w-32 shrink-0">
            <Select
              aria-label="模块"
              placeholder="模块"
              clearable
              value={module}
              onChange={event => setModule(event.target.value)}
            >
              <option value="instances">实例管理</option>
              <option value="environments">环境配置</option>
              <option value="nginx">Nginx 配置</option>
              <option value="agents">Agent 管理</option>
              <option value="spug">Spug 发布</option>
              <option value="audit">审计日志</option>
            </Select>
          </div>
          <div className="w-32 shrink-0">
            <Select
              aria-label="结果"
              placeholder="结果"
              clearable
              value={result}
              onChange={event => setResult(event.target.value)}
            >
              <option value="success">成功</option>
              <option value="failure">失败</option>
            </Select>
          </div>
          <Button
            variant="outline"
            className="ns-btn-accent-outline ml-auto shrink-0"
            onClick={openExport}
            disabled={exportLoading}
          >
            <Download /> 导出
          </Button>
          <Button
            variant="outline"
            className="ns-btn-danger shrink-0"
            onClick={openClear}
            disabled={clearMutation.isPending}
          >
            <Trash2 /> 清空
          </Button>
          <span className="shrink-0 text-xs text-[var(--ns-text-muted)]">共 {total} 条</span>
        </div>

        {auditQuery.isLoading ? (
          <div className="flex items-center gap-2 px-5 py-10 text-sm text-[var(--ns-text-muted)]">
            <Spinner /> 加载审计日志
          </div>
        ) : auditQuery.error ? (
          <ErrorBox message={(auditQuery.error as Error).message} />
        ) : items.length === 0 ? (
          <EmptyState
            title={allTotal > 0 ? '没有匹配的审计日志' : '暂无审计日志'}
            description={
              allTotal > 0 ? '调整搜索或筛选条件' : '实例上下线、环境与 nginx 配置操作将在此留痕'
            }
          />
        ) : (
          <>
            <div className="ns-table-scroll">
              <table className="ns-data-table w-full min-w-[1100px] table-fixed text-center text-sm">
                <colgroup>
                  <col className="w-[14%]" />
                  <col className="w-[11%]" />
                  <col className="w-[16%]" />
                  <col className="w-[25%]" />
                  <col className="w-[13%]" />
                  <col className="w-[9%]" />
                  <col className="w-[12%]" />
                </colgroup>
                <thead className="sticky top-0 z-10 bg-[var(--ns-table-head-bg)] text-center text-xs font-semibold text-[var(--ns-text-muted)]">
                  <tr>
                    <th className="px-4 py-3 font-semibold">
                      <AppTooltip
                        label="浏览器本地时区，格式：YYYY/MM/DD HH:mm；详情显示到秒"
                        placement="top"
                      >
                        <span className="inline-flex items-center gap-1">
                          时间
                          <Info className="h-3 w-3 text-[var(--ns-text-muted)]" />
                        </span>
                      </AppTooltip>
                    </th>
                    <th className="px-4 py-3 font-semibold">模块</th>
                    <th className="px-4 py-3 font-semibold">操作</th>
                    <th className="px-4 py-3 font-semibold">目标</th>
                    <th className="px-4 py-3 font-semibold">来源 IP</th>
                    <th className="px-4 py-3 font-semibold">结果</th>
                    <th className="px-4 py-3 font-semibold">详情</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ns-border)]">
                  {items.map(item => {
                    const failed = auditResultIsFailure(item.result);
                    const ResultIcon = failed ? XCircle : CheckCircle2;
                    return (
                      <tr key={item.id} className="ns-table-row-hover">
                        <td className="whitespace-nowrap px-4 py-3 text-[var(--ns-text-muted)]">
                          {formatAuditTime(item.at)}
                        </td>
                        <td className="px-4 py-3">
                          <Badge tone={auditModuleTone(item.module)}>
                            {auditModuleLabel(item.module)}
                          </Badge>
                        </td>
                        <td className="px-4 py-3 text-[var(--ns-text)]">{item.action || '-'}</td>
                        <td className="min-w-0 px-4 py-3">
                          <AppTooltip
                            label={item.target}
                            wrap
                            wrapAlign="center"
                            disabled={!item.target}
                            className="block min-w-0"
                          >
                            <span className="block truncate text-emerald-700 dark:text-emerald-300">
                              {item.target || '-'}
                            </span>
                          </AppTooltip>
                        </td>
                        <td className="mono px-4 py-3 text-[var(--ns-text-muted)]">
                          {item.ip || '-'}
                        </td>
                        <td className="px-4 py-3">
                          <Badge tone={failed ? 'red' : 'green'}>
                            <ResultIcon className="h-3 w-3" />
                            {failed ? '失败' : '成功'}
                          </Badge>
                        </td>
                        <td className="px-4 py-3">
                          <Button
                            variant="ghost"
                            size="sm"
                            className="ns-row-action ns-row-action-view ns-row-action-text"
                            onClick={() => setDetailItem(item)}
                          >
                            <Search /> 查看
                          </Button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            <Pagination
              page={currentPage}
              pageSize={pageSize}
              total={total}
              onPageChange={setPage}
              onPageSizeChange={size => {
                setPageSize(size);
                setPage(1);
              }}
            />
          </>
        )}
      </Card>

      <AuditDetailsDialog item={detailItem} onOpenChange={open => !open && setDetailItem(null)} />
      <ExportDialog
        open={exportOpen}
        onOpenChange={setExportOpen}
        title="审计日志"
        description={`将当前筛选后的 ${exportItems.length} 条审计日志进行导出`}
        filenamePrefix="审计日志"
        items={exportItems}
        columns={auditExportColumns}
        successText={`已导出 ${exportItems.length} 条审计日志`}
        onExported={async count => {
          await api.post('/api/audit', {
            module: 'audit',
            action: '导出审计日志',
            target: `${count} 条`,
            detail: '所有审计日志已导出',
          });
        }}
      />
      <ConfirmDialog
        open={clearOpen}
        title="清空日志记录"
        description="清空后不可恢复"
        detail={`确定清空当前筛选后的 ${total} 条审计日志吗？`}
        confirmText="确认清空"
        busy={clearMutation.isPending}
        onOpenChange={open => !open && setClearOpen(false)}
        onConfirm={() => clearMutation.mutate()}
      />
    </div>
  );
}
