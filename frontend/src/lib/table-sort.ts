export type SortDirection = 'asc' | 'desc';

export type SortState<K extends string> = { key: K; direction: SortDirection } | null;

export type SortValue = string | number | null | undefined;

const collator = new Intl.Collator('zh-CN', { numeric: true, sensitivity: 'base' });

export function nextSortState<K extends string>(current: SortState<K>, key: K): SortState<K> {
  if (!current || current.key !== key) {
    return { key, direction: 'asc' };
  }
  if (current.direction === 'asc') {
    return { key, direction: 'desc' };
  }
  return null;
}

export function rowNumberForDisplay(
  offsetIndex: number,
  total: number,
  descending: boolean
): number {
  return descending ? total - offsetIndex : offsetIndex + 1;
}

export function sortRows<T, K extends string>(
  rows: T[],
  sort: SortState<K>,
  valueOf: (row: T, key: K, index: number) => SortValue
): T[] {
  if (!sort) {
    return rows;
  }
  const activeSort = sort;
  return rows
    .map((row, index) => ({ row, index, value: valueOf(row, activeSort.key, index) }))
    .sort((left, right) => {
      const leftEmpty = isEmptyValue(left.value);
      const rightEmpty = isEmptyValue(right.value);
      if (leftEmpty && rightEmpty) {
        return left.index - right.index;
      }
      if (leftEmpty) {
        return 1;
      }
      if (rightEmpty) {
        return -1;
      }
      const compared = compareValues(left.value, right.value);
      if (compared === 0) {
        return left.index - right.index;
      }
      return activeSort.direction === 'asc' ? compared : -compared;
    })
    .map(item => item.row);
}

function isEmptyValue(value: SortValue): boolean {
  return (
    value === null || value === undefined || (typeof value === 'string' && value.trim() === '')
  );
}

function compareValues(left: SortValue, right: SortValue): number {
  if (typeof left === 'number' && typeof right === 'number') {
    return left - right;
  }
  return collator.compare(String(left), String(right));
}
