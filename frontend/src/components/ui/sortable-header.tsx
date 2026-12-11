import { ArrowDown, ArrowUp, ArrowUpDown } from 'lucide-react';
import type { SortState } from '@/lib/table-sort';
import { AppTooltip } from '@/components/feedback/app-tooltip';

export function SortableHeader<K extends string>({
  label,
  column,
  sort,
  onSort,
  className,
}: {
  label: string;
  column: K;
  sort: SortState<K>;
  onSort: (key: K) => void;
  className?: string;
}) {
  const active = sort?.key === column;
  const direction = active ? sort.direction : null;
  const Icon = direction === 'asc' ? ArrowUp : direction === 'desc' ? ArrowDown : ArrowUpDown;
  const hint = !active ? '点击升序' : direction === 'asc' ? '点击降序' : '点击恢复默认顺序';

  return (
    <th
      className={className}
      aria-sort={direction === 'asc' ? 'ascending' : direction === 'desc' ? 'descending' : 'none'}
    >
      <AppTooltip label={hint} className="inline-flex">
        <button
          type="button"
          onClick={() => onSort(column)}
          className="inline-flex cursor-pointer select-none items-center justify-center gap-1 font-semibold transition hover:text-[var(--ns-accent-strong)]"
        >
          <span>{label}</span>
          <Icon
            size={13}
            aria-hidden="true"
            className={
              active ? 'text-[var(--ns-accent-strong)]' : 'text-[var(--ns-text-muted)] opacity-60'
            }
          />
        </button>
      </AppTooltip>
    </th>
  );
}
