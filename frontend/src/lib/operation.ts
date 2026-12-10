import type { OperationItem } from '@/lib/api';

export function verifyTooltip(item: OperationItem): string {
  const parts: string[] = [item.verifyMessage];
  if (item.verifyPath && !item.verifyMessage?.includes(item.verifyPath)) {
    parts.push(item.verifyPath);
  }
  if (item.verifyRound) {
    parts.push(`第 ${item.verifyRound} 轮`);
  }
  return parts.filter(Boolean).join(' · ') || '-';
}