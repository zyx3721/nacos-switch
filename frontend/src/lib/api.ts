export type BatchPlan = Record<string, string[][]>;

export type BatchPlanGroup = {
  index: number;
  label: string;
  addresses: string[];
  state: 'available' | 'pending_online' | 'completed' | 'locked';
};

export type BatchPlanService = {
  groups: BatchPlanGroup[];
  currentGroup: number;
  phase: string;
};

export type BatchPlanView = Record<string, BatchPlanService>;

export type BatchPlanServiceProgress = {
  serviceName: string;
  totalGroups: number;
  currentGroup: number;
  phase: 'idle' | 'offlined';
  initial: boolean;
};

export type BatchPlanProgress = {
  environmentId: number;
  environmentName: string;
  hasBatchPlan: boolean;
  services: BatchPlanServiceProgress[];
};

export type BatchPlanResetResult = {
  reset: boolean;
  resetServices: string[];
};

export type BatchPlanAdjustItem = {
  serviceName: string;
  targetGroup: number;
};

export type BatchPlanAdjustChange = {
  serviceName: string;
  previousGroup: number;
  previousPhase: 'idle' | 'offlined';
  currentGroup: number;
  totalGroups: number;
};

export type BatchPlanAdjustResult = {
  updated: BatchPlanAdjustChange[];
};

export type BatchBundle = {
  name?: string;
  services: string[];
};

export type Environment = {
  id: number;
  name: string;
  version: string;
  serverUrl: string;
  namespace: string;
  group: string;
  cluster: string;
  username: string;
  hasPassword: boolean;
  hasToken: boolean;
  parallel: number;
  offlineVerifyBufferSec?: number;
  offlineVerifyIntervalSec?: number;
  offlineVerifyMaxAttempts?: number;
  offlineVerifyMultiplier?: number;
  onlineVerifyIntervalSec?: number;
  onlineVerifyMaxAttempts?: number;
  verifyBufferSec?: number;
  verifyIntervalSec?: number;
  verifyMaxAttempts?: number;
  nginxTargetId: number | null;
  nginxTargetIds: number[];
  batchPlan?: BatchPlan;
  batchBundles?: BatchBundle[];
  hasBatchPlan?: boolean;
  hasBatchBundles?: boolean;
  spugAppId?: number | null;
  spugDeployMap?: Record<string, number>;
  spugBindings?: SpugBinding[];
  spugHostAliases?: Record<string, string>;
  spugRequireOffline?: boolean;
  spugPollIntervalSec?: number;
  spugPollMaxMinutes?: number;
  hasSpugBinding?: boolean;
  enabled: boolean;
  sortOrder?: number;
  remark: string;
  createdAt: string;
  updatedAt: string;
};

export type SpugConfig = {
  baseUrl: string;
  username: string;
  version: 'auto' | '3.x' | '4.x' | string;
  enabled: boolean;
  cacheMinutes: number;
  requestTimeoutSec: number;
  hasPassword: boolean;
  lastCheckAt: string;
  updatedAt: string;
};

export type SpugCapabilities = {
  supportsGray: boolean;
  supportsFailRetry: boolean;
  hasDeployStatus: boolean;
  hasFailHostIDs: boolean;
  executeReturnsToken: boolean;
};

export type SpugVersionInfo = {
  family: string;
  endpoint: string;
  capabilities: SpugCapabilities;
};

export type SpugApp = {
  id: number;
  name: string;
  key: string;
  desc: string;
};

export type SpugDeploy = {
  id: number;
  app_id: number;
  env_id: number;
  host_ids: number[];
  extend: string;
  is_audit: boolean;
  app_name: string;
  app_key: string;
  env_name: string;
};

export type SpugBinding = {
  appId: number;
  serviceDeploys: Record<string, number>;
};

export type SpugHost = {
  id: number;
  name: string;
  hostname: string;
  port: number;
  desc: string;
  group_ids?: number[];
  private_ip_address?: string | string[];
  public_ip_address?: string | string[];
};

export type SpugCommit = {
  id: string;
  author: string;
  date: string;
  message: string;
};

export type SpugVersions = {
  branches: Record<string, SpugCommit[]>;
  tags: Record<string, SpugCommit>;
};

export type SpugHostMatch = {
  instance: string;
  hostId: number;
  hostName: string;
  status: 'matched' | 'conflict' | 'not_found' | 'outside_pool' | string;
  message?: string;
};

export type SpugServicePreview = {
  serviceName: string;
  deployId: number;
  deployName: string;
  appId: number;
  appName: string;
  extend: string;
  isAudit: boolean;
  hosts: SpugHostMatch[];
  hostIds: number[];
  warnings: string[];
  versionRequired: boolean;
};

export type SpugExistingRequest = {
  id: number;
  deployId: number;
  name: string;
  status: string;
  hostIds: number[];
};

export type SpugPreviewResult = {
  services: SpugServicePreview[];
  warnings: string[];
  existingRequests: SpugExistingRequest[];
  versions: Record<string, SpugVersions>;
  versionErrors?: Record<string, string>;
  versionInfo: SpugVersionInfo;
};

export type SpugCreateLink = {
  serviceName: string;
  serviceNames?: string[];
  deployId: number;
  appId: number;
  requestId: number;
  status: string;
  hostIds: number[];
  addresses?: string[];
  executed?: boolean;
  executeError?: string;
  url: string;
  warning?: string;
};

export type SpugReleaseMonitor = {
  id: number;
  batchId: string;
  envId: number;
  envName?: string;
  operationId: number;
  requestId: number;
  serviceNames: string[];
  addresses: string[];
  nginxTargetIds: number[];
  releaseStatus: 'monitoring' | 'success' | 'failed' | 'unknown' | string;
  restoreStatus:
    | 'pending'
    | 'waiting_online'
    | 'online_timeout'
    | 'restored'
    | 'failed'
    | 'not_found'
    | 'no_target'
    | 'not_run'
    | 'skipped'
    | string;
  mode: string;
  attempts: number;
  lastStatus: string;
  lastError: string;
  pollIntervalSec: number;
  deadlineAt: string;
  lastPollAt: string;
  createdAt: string;
  updatedAt: string;
  finishedAt: string;
};

export type SpugDeployVersion = {
  branch: string;
  commit: string;
  tag: string;
  repositoryId: number;
};

export type SpugCreateResult = {
  batchId: string;
  links: SpugCreateLink[];
  warnings: string[];
  monitors: SpugReleaseMonitor[];
  autoExecuteBlocked?: boolean;
};

export type SpugReleaseLogItem = {
  key: string;
  id: string;
  title: string;
  status: string;
  step: number;
  data: string;
  truncated: boolean;
};

export type SpugReleaseLogs = {
  requestId: number;
  status: string;
  statusLabel: string;
  outputs: SpugReleaseLogItem[];
  truncated: boolean;
  full: boolean;
  pollIntervalSec: number;
  deadlineAt: string;
  releaseStatus: string;
  restoreStatus: string;
  updatedAt: string;
  statusTerminal: boolean;
};

export type NginxTarget = {
  id: number;
  name: string;
  agentId: number;
  agentName: string;
  agentStatus: string;
  confPath: string;
  enabled: boolean;
  remark: string;
  createdAt: string;
  updatedAt: string;
};

export type Agent = {
  id: number;
  uuid: string;
  hostname: string;
  platform: string;
  arch: string;
  version: string;
  ip: string;
  role: string;
  roles?: string[];
  serviceLogs?: Record<string, string>;
  logPaths: string[];
  ips: string[];
  status: string;
  autoUpdate: boolean;
  lastSeenAt: string;
  createdAt: string;
  updatedAt: string;
  latestVersion: string;
  latestSha256: string;
  updateAvailable: boolean;
  online: boolean;
};

export type AgentToken = {
  id: number;
  name: string;
  token: string;
  hostname: string;
  enabled: boolean;
  lastSeenAt: string;
  createdAt: string;
  updatedAt: string;
};

export type AgentPushResult = {
  agentId: number;
  hostname: string;
  ip: string;
  arch: string;
  agentVersion: string;
  targetVersion: string;
  status: 'pushed' | 'skipped' | 'failed';
  message: string;
};

export type AgentPushResponse = {
  platform: string;
  arch: string;
  total: number;
  pushed: number;
  skipped: number;
  failed: number;
  results: AgentPushResult[];
};

export type AgentBinary = {
  id: number;
  platform: string;
  arch: string;
  version: string;
  goVersion: string;
  fileName: string;
  sha256: string;
  size: number;
  createdAt: string;
};

export type AgentTask = {
  id: number;
  taskKey: string;
  agentId: number;
  type: string;
  payload: string;
  status: string;
  result: string;
  error: string;
  operatorIp: string;
  createdAt: string;
  startedAt: string;
  finishedAt: string;
};

export type Instance = {
  serviceName: string;
  cluster: string;
  ip: string;
  port: number;
  weight: number;
  app: string;
  metadata: Record<string, string>;
  enabled: boolean;
  healthy: boolean;
  ephemeral: boolean;
};

export type InstanceLoadResult = {
  instances: Instance[];
  services: number;
  warnings: string[];
  elapsedMs: number;
  batchPlans?: BatchPlanView;
  batchBundles?: BatchBundle[];
  batchWarnings?: string[];
};

export type NginxTargetRef = {
  id: number;
  name: string;
};

export type NginxMatched = {
  kind: string;
  lineStart: number;
  lineEnd: number;
};

export type NginxTargetResult = {
  targetId: number;
  targetName: string;
  result: string;
  message: string;
  changed: boolean;
  backupFile: string;
  matched: NginxMatched[];
};

export type Operation = {
  id: number;
  envId: number;
  envName: string;
  action: string;
  nginxTargetId: number | null;
  nginxTarget: string;
  nginxTargetIds: number[];
  nginxTargets: NginxTargetRef[];
  sourceIp: string;
  note: string;
  total: number;
  success: number;
  skipped: number;
  failed: number;
  status: string;
  message: string;
  verifyStatus: string;
  verifyMessage: string;
  verifyPhase: string;
  verifyRound: number;
  verifyBufferSec: number;
  verifyIntervalSec: number;
  verifyMaxAttempts: number;
  verifyTotalAttempts: number;
  verifyDeadlineAt: string;
  remainingSec: number;
  startedAt: string;
  finishedAt: string;
};

export type OperationItem = {
  id: number;
  operationId: number;
  serviceName: string;
  ip: string;
  port: number;
  cluster: string;
  prevEnabled: boolean;
  result: string;
  nginxResult: string;
  nginxResults: NginxTargetResult[];
  message: string;
  verifyResult: string;
  verifyMessage: string;
  verifyRound: number;
  verifyPath: string;
  durationMs: number;
};

export type NginxChange = {
  id: number;
  targetId: number;
  operationId: number | null;
  address: string;
  kind: string;
  lineStart: number;
  lineEnd: number;
  backupFile: string;
  state: string;
  createdAt: string;
  restoredAt: string;
};

export type NginxScan = {
  locations: {
    start: number;
    end: number;
    addresses: string[];
    proxyPasses: string[];
    file?: string;
  }[];
  servers: {
    line: number;
    address: string;
    upstream: string;
    upstreamStart: number;
    serverCount: number;
    file?: string;
  }[];
  markers: {
    address: string;
    kind: string;
    lineStart: number;
    lineEnd: number;
    file?: string;
  }[];
};

export type AuditEntry = {
  id: number;
  at: string;
  module: string;
  ip: string;
  action: string;
  target: string;
  detail: string;
  result: string;
  operationId: number;
};

export type AuditResponse = {
  items: AuditEntry[];
  total: number;
  allTotal: number;
  limit: number;
  offset: number;
};

export type VisitorEntry = {
  ip: string;
  userAgent: string;
  lastPath: string;
  firstSeen: string;
  lastSeen: string;
  lastActive?: string;
  requests: number;
};

export type VisitorsResponse = {
  items: VisitorEntry[];
  selfIp: string;
  onlineWindowSec: number;
};

export type DashboardTrendPoint = {
  date: string;
  success: number;
  partial: number;
  failed: number;
  running: number;
};

export type DashboardData = {
  environments: { total: number; enabled: number };
  agents: { total: number; online: number };
  nginxTargets: { total: number; enabled: number };
  operations24h: { operations: number; success: number; failed: number; successRate: number };
  activeNginxChanges: number;
  operationTrend: DashboardTrendPoint[];
  recentOperations: Operation[];
  recentAudits: AuditEntry[];
};

async function request<T>(
  path: string,
  init?: RequestInit,
  options?: { timeoutMs?: number }
): Promise<T> {
  const headers = new Headers(init?.headers);
  if (!(init?.body instanceof FormData)) {
    headers.set('Content-Type', 'application/json');
  }
  const controller = options?.timeoutMs ? new AbortController() : null;
  const timer = controller ? window.setTimeout(() => controller.abort(), options?.timeoutMs) : null;
  try {
    const response = await fetch(path, {
      ...init,
      headers,
      ...(controller ? { signal: controller.signal } : {}),
    });
    let payload: { code?: number; message?: string; data?: T } = {};
    try {
      payload = await response.json();
    } catch {
      payload = {};
    }
    if (!response.ok || payload.code !== 0) {
      throw new Error(payload.message || `请求失败（HTTP ${response.status}）`);
    }
    return payload.data as T;
  } catch (error) {
    if (controller?.signal.aborted) {
      throw new Error(`请求超时（${Math.round((options?.timeoutMs ?? 0) / 1000)} 秒）`);
    }
    throw error;
  } finally {
    if (timer !== null) {
      window.clearTimeout(timer);
    }
  }
}

export const api = {
  get: <T>(path: string) => request<T>(path),
  post: <T>(path: string, body?: unknown, options?: { timeoutMs?: number }) =>
    request<T>(path, { method: 'POST', body: JSON.stringify(body ?? {}) }, options),
  put: <T>(path: string, body: unknown) =>
    request<T>(path, { method: 'PUT', body: JSON.stringify(body) }),
  del: <T>(path: string) => request<T>(path, { method: 'DELETE' }),
  upload: async <T>(path: string, form: FormData) => {
    const response = await fetch(path, { method: 'POST', body: form });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok || payload.code !== 0) {
      throw new Error(payload.message || `上传失败（HTTP ${response.status}）`);
    }
    return payload.data as T;
  },
};

export type OperationEvent = {
  type: string;
  data: Record<string, unknown>;
};

export function subscribeOperation(
  operationId: number,
  onEvent: (event: OperationEvent) => void
): () => void {
  const source = new EventSource(`/api/operations/${operationId}/events`);
  const types = [
    'snapshot',
    'operation_started',
    'item_finished',
    'operation_verifying',
    'operation_verify_round',
    'operation_verified',
    'operation_finished',
  ];
  const handlers: { type: string; handler: (event: MessageEvent) => void }[] = [];
  for (const type of types) {
    const handler = (event: MessageEvent) => {
      try {
        const data = JSON.parse(event.data) as Record<string, unknown>;
        onEvent({ type, data });
        if (type === 'operation_finished') {
          source.close();
          return;
        }
        if (type === 'snapshot') {
          const operation = data.operation as { status?: string } | undefined;
          if (operation?.status && operation.status !== 'running') {
            source.close();
          }
        }
      } catch {
        return;
      }
    };
    source.addEventListener(type, handler);
    handlers.push({ type, handler });
  }
  return () => {
    for (const item of handlers) {
      source.removeEventListener(item.type, item.handler);
    }
    source.close();
  };
}
