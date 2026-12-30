import type { BatchBundle, BatchPlan, Environment, NginxTarget, SpugBinding } from '@/lib/api';
import type { ExportColumn } from '@/lib/export-data';
import type { EnvironmentForm } from '@/components/dialogs/environment-dialog';

export type EnvironmentSortKey =
  'index' | 'name' | 'version' | 'serverUrl' | 'namespace' | 'group' | 'cluster' | 'remark';

export function environmentTargetIDs(environment: Environment): number[] {
  if (environment.nginxTargetIds?.length) return environment.nginxTargetIds;
  return environment.nginxTargetId ? [environment.nginxTargetId] : [];
}

function environmentSpugBindings(environment: Environment): SpugBinding[] {
  if (environment.spugBindings?.length) return environment.spugBindings;
  const deployMap = environment.spugDeployMap ?? {};
  if (environment.spugAppId && Object.keys(deployMap).length > 0) {
    return [{ appId: environment.spugAppId, serviceDeploys: deployMap }];
  }
  return [];
}

export function environmentToForm(environment: Environment): EnvironmentForm {
  return {
    name: environment.name,
    version: environment.version,
    serverUrl: environment.serverUrl,
    namespace: environment.namespace,
    group: environment.group,
    cluster: environment.cluster,
    username: environment.username,
    password: '',
    accessToken: '',
    parallel: environment.parallel,
    offlineVerifyBufferSec: environment.offlineVerifyBufferSec ?? environment.verifyBufferSec ?? 10,
    offlineVerifyIntervalSec:
      environment.offlineVerifyIntervalSec ?? environment.verifyIntervalSec ?? 5,
    offlineVerifyMaxAttempts:
      environment.offlineVerifyMaxAttempts ?? environment.verifyMaxAttempts ?? 4,
    offlineVerifyMultiplier: environment.offlineVerifyMultiplier ?? 3,
    onlineVerifyIntervalSec: environment.onlineVerifyIntervalSec ?? 5,
    onlineVerifyMaxAttempts: environment.onlineVerifyMaxAttempts ?? 4,
    nginxTargetIds: environmentTargetIDs(environment),
    batchPlan: environment.batchPlan ?? {},
    batchBundles: (environment.batchBundles ?? []).map(bundle => ({
      name: bundle.name ?? '',
      services: [...bundle.services],
    })),
    spugBindings: environmentSpugBindings(environment),
    spugHostAliases: environment.spugHostAliases ?? {},
    spugRequireOffline: environment.spugRequireOffline ?? true,
    spugPollIntervalSec: environment.spugPollIntervalSec ?? 3,
    spugPollMaxMinutes: environment.spugPollMaxMinutes ?? 30,
    enabled: environment.enabled,
    remark: environment.remark,
  };
}

export function nextCopyName(source: Environment, all: Environment[]): string {
  const base = `${source.name} 副本`;
  const names = new Set(all.map(item => item.name));
  if (!names.has(base)) return base;
  for (let index = 2; ; index += 1) {
    const candidate = `${base} ${index}`;
    if (!names.has(candidate)) return candidate;
  }
}

export function targetNames(targets: NginxTarget[], ids: number[] | undefined): string {
  const names = (ids ?? []).map(id => targets.find(item => item.id === id)?.name ?? `#${id}`);
  return names.length ? names.join('、') : '-';
}

export function environmentBatchPlanCount(plan: BatchPlan | undefined): number {
  return Object.keys(plan ?? {}).length;
}

export function environmentBatchBundleCount(bundles: BatchBundle[] | undefined): number {
  return (bundles ?? []).length;
}

export function normalizeBatchBundles(
  plan: BatchPlan | undefined,
  bundles: BatchBundle[] | undefined
): BatchBundle[] {
  const validServices = new Set(Object.keys(plan ?? {}));
  const used = new Set<string>();
  const result: BatchBundle[] = [];
  for (const bundle of bundles ?? []) {
    const services: string[] = [];
    for (const raw of bundle.services ?? []) {
      const serviceName = raw.trim();
      if (!serviceName || !validServices.has(serviceName) || used.has(serviceName)) continue;
      if (services.includes(serviceName)) continue;
      services.push(serviceName);
    }
    if (services.length < 2) continue;
    services.forEach(serviceName => used.add(serviceName));
    const name = (bundle.name ?? '').trim();
    result.push({
      ...(name ? { name } : {}),
      services: services.sort((left, right) => left.localeCompare(right)),
    });
  }
  return result;
}

export const environmentExportColumns: ExportColumn<Environment>[] = [
  { id: 'index', header: '序号', value: (_item, index) => index + 1 },
  { id: 'name', header: '名称', value: item => item.name },
  { id: 'version', header: '版本', value: item => item.version },
  { id: 'serverUrl', header: '地址', value: item => item.serverUrl },
  { id: 'namespace', header: '命名空间', value: item => item.namespace },
  { id: 'group', header: '分组', value: item => item.group },
  { id: 'cluster', header: '集群', value: item => item.cluster },
  {
    id: 'nginxTarget',
    header: 'nginx 目标',
    value: item => {
      const count = environmentTargetIDs(item).length;
      return count ? `已绑定 ${count} 个` : '未绑定';
    },
  },
  {
    id: 'batchPlan',
    header: '分批计划',
    value: item => (environmentBatchPlanCount(item.batchPlan) ? '已配置' : '未配置'),
  },
  { id: 'enabled', header: '状态', value: item => (item.enabled ? '启用' : '停用') },
  { id: 'remark', header: '备注', value: item => item.remark || '-' },
];

export function enabledPayload(environment: Environment, enabled: boolean) {
  return {
    name: environment.name,
    version: environment.version,
    serverUrl: environment.serverUrl,
    namespace: environment.namespace,
    group: environment.group,
    cluster: environment.cluster,
    username: environment.username,
    parallel: environment.parallel,
    offlineVerifyBufferSec: environment.offlineVerifyBufferSec ?? environment.verifyBufferSec ?? 10,
    offlineVerifyIntervalSec:
      environment.offlineVerifyIntervalSec ?? environment.verifyIntervalSec ?? 5,
    offlineVerifyMaxAttempts:
      environment.offlineVerifyMaxAttempts ?? environment.verifyMaxAttempts ?? 4,
    offlineVerifyMultiplier: environment.offlineVerifyMultiplier ?? 3,
    onlineVerifyIntervalSec: environment.onlineVerifyIntervalSec ?? 5,
    onlineVerifyMaxAttempts: environment.onlineVerifyMaxAttempts ?? 4,
    nginxTargetId: environment.nginxTargetId,
    nginxTargetIds: environmentTargetIDs(environment),
    batchPlan: environment.batchPlan ?? {},
    batchBundles: environment.batchBundles ?? [],
    spugBindings: environmentSpugBindings(environment),
    spugHostAliases: environment.spugHostAliases ?? {},
    spugRequireOffline: environment.spugRequireOffline ?? true,
    spugPollIntervalSec: environment.spugPollIntervalSec ?? 3,
    spugPollMaxMinutes: environment.spugPollMaxMinutes ?? 30,
    enabled,
    remark: environment.remark,
  };
}
