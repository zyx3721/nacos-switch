import { CheckCircle2, Copy, Pencil, PlugZap, Trash2, XCircle } from 'lucide-react';
import type { Environment, NginxTarget } from '@/lib/api';
import type { EnvironmentSortKey } from '@/lib/environment';
import { environmentTargetIDs, targetNames } from '@/lib/environment';
import type { SortState } from '@/lib/table-sort';
import { rowNumberForDisplay } from '@/lib/table-sort';
import { Button } from '@/components/ui/button';
import { Pagination } from '@/components/ui/pagination';
import { tableEffectivePageSize } from '@/components/ui/pagination-constants';
import { SortableHeader } from '@/components/ui/sortable-header';
import { BindingTag, EnabledTag } from '@/components/status';
import { AppTooltip } from '@/components/feedback/app-tooltip';

export function EnvironmentTable({
  environments,
  targets,
  sort,
  page,
  pageSize,
  total,
  indexDescending,
  testPending,
  togglePending,
  onSort,
  onPageChange,
  onPageSizeChange,
  onEdit,
  onCopy,
  onTest,
  onToggle,
  onDelete,
}: {
  environments: Environment[];
  targets: NginxTarget[];
  sort: SortState<EnvironmentSortKey>;
  page: number;
  pageSize: number;
  total: number;
  indexDescending: boolean;
  testPending: boolean;
  togglePending: boolean;
  onSort: (key: EnvironmentSortKey) => void;
  onPageChange: (page: number) => void;
  onPageSizeChange: (size: number) => void;
  onEdit: (environment: Environment) => void;
  onCopy: (environment: Environment) => void;
  onTest: (environment: Environment) => void;
  onToggle: (environment: Environment) => void;
  onDelete: (environment: Environment) => void;
}) {
  const effectivePageSize = tableEffectivePageSize(pageSize, total);
  return (
    <>
      <div className="ns-table-scroll">
        <table className="ns-data-table w-full min-w-[1280px] table-fixed text-center text-sm">
          <colgroup>
            <col className="w-[5%]" />
            <col className="w-[9%]" />
            <col className="w-[5%]" />
            <col className="w-[15%]" />
            <col className="w-[8%]" />
            <col className="w-[11%]" />
            <col className="w-[7%]" />
            <col className="w-[7%]" />
            <col className="w-[6%]" />
            <col className="w-[9%]" />
            <col className="w-[18%]" />
          </colgroup>
          <thead className="sticky top-0 z-10 bg-[var(--ns-table-head-bg)] text-center text-xs font-semibold text-[var(--ns-text-muted)] backdrop-blur">
            <tr>
              <SortableHeader
                label="序号"
                column="index"
                sort={sort}
                onSort={onSort}
                className="px-4 py-3 font-semibold"
              />
              <SortableHeader
                label="名称"
                column="name"
                sort={sort}
                onSort={onSort}
                className="px-4 py-3 font-semibold"
              />
              <SortableHeader
                label="版本"
                column="version"
                sort={sort}
                onSort={onSort}
                className="px-4 py-3 font-semibold"
              />
              <SortableHeader
                label="地址"
                column="serverUrl"
                sort={sort}
                onSort={onSort}
                className="px-4 py-3 font-semibold"
              />
              <SortableHeader
                label="命名空间"
                column="namespace"
                sort={sort}
                onSort={onSort}
                className="px-4 py-3 font-semibold"
              />
              <SortableHeader
                label="分组"
                column="group"
                sort={sort}
                onSort={onSort}
                className="px-4 py-3 font-semibold"
              />
              <SortableHeader
                label="集群"
                column="cluster"
                sort={sort}
                onSort={onSort}
                className="px-4 py-3 font-semibold"
              />
              <th className="px-4 py-3 font-semibold">nginx 目标</th>
              <th className="px-4 py-3 font-semibold">状态</th>
              <SortableHeader
                label="备注"
                column="remark"
                sort={sort}
                onSort={onSort}
                className="px-4 py-3 font-semibold"
              />
              <th className="px-4 py-3 font-semibold">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--ns-border)]">
            {environments.map((environment, index) => (
              <tr key={environment.id} className="ns-table-row-hover">
                <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                  {rowNumberForDisplay(
                    (page - 1) * effectivePageSize + index,
                    total,
                    indexDescending
                  )}
                </td>
                <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                  <AppTooltip
                    label={environment.name}
                    wrap
                    wrapAlign="center"
                    maxWidth={360}
                    className="block"
                  >
                    <span className="mx-auto block max-w-[120px] truncate">{environment.name}</span>
                  </AppTooltip>
                </td>
                <td className="whitespace-nowrap px-4 py-3 text-[var(--ns-text-muted)]">
                  {environment.version}
                </td>
                <td className="mono px-4 py-3 text-xs text-[var(--ns-text)]">
                  <AppTooltip
                    label={environment.serverUrl}
                    wrap
                    wrapAlign="center"
                    maxWidth={360}
                    className="block"
                  >
                    <span className="mx-auto block max-w-[200px] truncate">
                      {environment.serverUrl}
                    </span>
                  </AppTooltip>
                </td>
                <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                  <AppTooltip
                    label={environment.namespace || undefined}
                    wrap
                    wrapAlign="center"
                    maxWidth={260}
                    className="block"
                  >
                    <span className="mx-auto block max-w-[96px] truncate">
                      {environment.namespace || '-'}
                    </span>
                  </AppTooltip>
                </td>
                <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                  <AppTooltip
                    label={environment.group || undefined}
                    wrap
                    wrapAlign="center"
                    maxWidth={260}
                    className="block"
                  >
                    <span className="mx-auto block max-w-[120px] truncate">
                      {environment.group || '-'}
                    </span>
                  </AppTooltip>
                </td>
                <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                  <AppTooltip
                    label={environment.cluster || undefined}
                    wrap
                    wrapAlign="center"
                    maxWidth={260}
                    className="block"
                  >
                    <span className="mx-auto block max-w-[100px] truncate">
                      {environment.cluster || '-'}
                    </span>
                  </AppTooltip>
                </td>
                <td className="px-4 py-3">
                  <AppTooltip
                    label={
                      environmentTargetIDs(environment).length
                        ? targetNames(targets, environmentTargetIDs(environment))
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
                  <AppTooltip
                    label={environment.remark || undefined}
                    wrap
                    wrapAlign="center"
                    maxWidth={360}
                    className="block"
                  >
                    <span className="mx-auto block max-w-[120px] truncate">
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
                        onClick={() => onEdit(environment)}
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
                        onClick={() => onCopy(environment)}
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
                        onClick={() => onTest(environment)}
                        disabled={testPending}
                      >
                        <PlugZap />
                      </Button>
                    </AppTooltip>
                    <AppTooltip
                      label={environment.enabled ? '已启用（点击停用）' : '已停用（点击启用）'}
                    >
                      <Button
                        variant="ghost"
                        size="sm"
                        aria-label={environment.enabled ? '停用环境' : '启用环境'}
                        className={`ns-row-action ${
                          environment.enabled ? 'ns-row-action-success' : 'ns-row-action-warning'
                        }`}
                        onClick={() => onToggle(environment)}
                        disabled={togglePending}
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
                        onClick={() => onDelete(environment)}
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
        page={page}
        pageSize={pageSize}
        total={total}
        onPageChange={onPageChange}
        onPageSizeChange={onPageSizeChange}
      />
    </>
  );
}
