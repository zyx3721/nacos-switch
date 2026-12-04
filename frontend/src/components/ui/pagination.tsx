import { ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight } from 'lucide-react';
import { Select } from '@/components/ui/input';
import { tablePageSizeOptions } from '@/components/ui/pagination-constants';
import { AppTooltip } from '@/components/feedback/app-tooltip';

export function Pagination({
  page,
  pageSize,
  total,
  onPageChange,
  onPageSizeChange,
  pageSizeOptions = tablePageSizeOptions,
}: {
  page: number;
  pageSize: number;
  total: number;
  onPageChange: (page: number) => void;
  onPageSizeChange: (pageSize: number) => void;
  pageSizeOptions?: number[];
}) {
  const all = pageSize === -1;
  const effectiveSize = all ? Math.max(total, 1) : pageSize;
  const totalPages = Math.max(1, Math.ceil(total / effectiveSize));
  const current = Math.min(Math.max(1, page), totalPages);
  const start = total === 0 ? 0 : (current - 1) * effectiveSize + 1;
  const end = Math.min(total, current * effectiveSize);

  return (
    <div className="ns-pagination">
      <span>
        显示 {start}-{end} 条，共 {total} 条
      </span>
      <label className="ns-pagination-size">
        每页
        <Select
          value={pageSize}
          onChange={event => onPageSizeChange(Number(event.target.value))}
          aria-label="每页条数"
        >
          {pageSizeOptions.map(size => (
            <option key={size} value={size}>
              {size === -1 ? '全部' : size}
            </option>
          ))}
        </Select>
        条
      </label>
      <div className="ns-page-buttons">
        <AppTooltip label="首页" disabled={current <= 1}>
          <button
            type="button"
            className="ns-page-btn"
            disabled={current <= 1}
            onClick={() => onPageChange(1)}
            aria-label="第一页"
          >
            <ChevronsLeft className="h-3.5 w-3.5" />
          </button>
        </AppTooltip>
        <AppTooltip label="上一页" disabled={current <= 1}>
          <button
            type="button"
            className="ns-page-btn"
            disabled={current <= 1}
            onClick={() => onPageChange(current - 1)}
            aria-label="上一页"
          >
            <ChevronLeft className="h-3.5 w-3.5" />
          </button>
        </AppTooltip>
        <span className="ns-page-current">
          {current} / {totalPages}
        </span>
        <AppTooltip label="下一页" disabled={current >= totalPages}>
          <button
            type="button"
            className="ns-page-btn"
            disabled={current >= totalPages}
            onClick={() => onPageChange(current + 1)}
            aria-label="下一页"
          >
            <ChevronRight className="h-3.5 w-3.5" />
          </button>
        </AppTooltip>
        <AppTooltip label="末页" disabled={current >= totalPages}>
          <button
            type="button"
            className="ns-page-btn"
            disabled={current >= totalPages}
            onClick={() => onPageChange(totalPages)}
            aria-label="最后一页"
          >
            <ChevronsRight className="h-3.5 w-3.5" />
          </button>
        </AppTooltip>
      </div>
    </div>
  );
}
