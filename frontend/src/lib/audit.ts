import type { AuditEntry } from '@/lib/api';

export type AuditDateRange = {
  start: string;
  end: string;
  startTime: string;
  endTime: string;
};

export const emptyAuditDateRange: AuditDateRange = {
  start: '',
  end: '',
  startTime: '',
  endTime: '',
};

export const auditModuleLabels: Record<string, string> = {
  instances: '实例管理',
  environments: '环境配置',
  nginx: 'Nginx 配置',
  agents: 'Agent 管理',
  audit: '审计日志',
  spug: 'Spug 发布',
};

export const auditModuleTones: Record<
  string,
  'pink' | 'blue' | 'green' | 'yellow' | 'cyan' | 'purple'
> = {
  instances: 'blue',
  environments: 'green',
  nginx: 'yellow',
  agents: 'purple',
  audit: 'pink',
  spug: 'cyan',
};

export function auditModuleLabel(module: string): string {
  return auditModuleLabels[module] ?? (module || '其他');
}

export function auditModuleTone(
  module: string
): 'pink' | 'blue' | 'green' | 'yellow' | 'cyan' | 'purple' {
  return auditModuleTones[module] ?? 'blue';
}

export function auditResultIsFailure(result: string): boolean {
  return result !== 'success';
}

export function auditResultLabel(result: string): string {
  return auditResultIsFailure(result) ? '失败' : '成功';
}

export function formatAuditTime(value: string, includeSeconds = false): string {
  if (!value) return '-';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '-';
  return new Intl.DateTimeFormat('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
    ...(includeSeconds ? { second: '2-digit' } : {}),
  }).format(date);
}

export function auditTimestamp(value: string): number | null {
  if (!value) return null;
  const timestamp = new Date(value).getTime();
  return Number.isNaN(timestamp) ? null : Math.floor(timestamp / 1000);
}

export function auditRangeBoundary(
  dateValue: string,
  timeValue: string,
  endOfDay: boolean
): number | null {
  const dateMatch = /^(\d{4})-(\d{2})-(\d{2})$/.exec(dateValue);
  if (!dateMatch) return null;
  const timeMatch = /^(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(
    timeValue || (endOfDay ? '23:59:59' : '00:00:00')
  );
  if (!timeMatch) return null;
  const year = Number(dateMatch[1]);
  const month = Number(dateMatch[2]);
  const day = Number(dateMatch[3]);
  const hour = Number(timeMatch[1]);
  const minute = Number(timeMatch[2]);
  const second = Number(timeMatch[3] ?? 0);
  if (hour > 23 || minute > 59 || second > 59) return null;
  const date = new Date(year, month - 1, day, hour, minute, second);
  if (
    Number.isNaN(date.getTime()) ||
    date.getFullYear() !== year ||
    date.getMonth() !== month - 1 ||
    date.getDate() !== day
  ) {
    return null;
  }
  return Math.floor(date.getTime() / 1000);
}

export function auditSearchText(item: AuditEntry): string {
  return [
    formatAuditTime(item.at, true),
    auditModuleLabel(item.module),
    item.action,
    item.target,
    item.ip,
    auditResultLabel(item.result),
    item.detail,
  ]
    .join(' ')
    .toLowerCase();
}
