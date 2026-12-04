export const tablePageSizeOptions = [10, 30, 50, 100, -1];
export const defaultTablePageSize = 50;

export function tableEffectivePageSize(pageSize: number, total: number) {
  return pageSize === -1 ? Math.max(total, 1) : pageSize;
}
