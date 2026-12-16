// instance.ts 提供实例展示、排序与导出字段定义。
import type { Instance } from '@/lib/api';
import type { ExportColumn } from '@/lib/export-data';

export type InstanceSortKey = 'index' | 'serviceName' | 'cluster' | 'address' | 'weight';

export function displayMetadata(metadata: Record<string, string> | undefined): string {
  return Object.keys(metadata ?? {}).length ? JSON.stringify(metadata) : '-';
}

export const instanceExportColumns: ExportColumn<Instance>[] = [
  { id: 'index', header: '序号', value: (_item, index) => index + 1 },
  { id: 'serviceName', header: '服务', value: item => item.serviceName },
  { id: 'cluster', header: '集群', value: item => item.cluster || '-' },
  { id: 'address', header: '地址', value: item => `${item.ip}:${item.port}` },
  { id: 'weight', header: '权重', value: item => item.weight },
  { id: 'healthy', header: '健康', value: item => (item.healthy ? '健康' : '异常') },
  { id: 'online', header: '上下线', value: item => (item.enabled ? '在线' : '离线') },
  { id: 'ephemeral', header: '类型', value: item => (item.ephemeral ? '临时' : '持久化') },
  {
    id: 'metadata',
    header: '元数据',
    value: item => displayMetadata(item.metadata),
  },
];
