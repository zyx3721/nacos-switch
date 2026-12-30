import { useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { RefreshCw, Rocket, TriangleAlert } from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  type Instance,
  type SpugCreateResult,
  type SpugDeployVersion,
  type SpugExistingRequest,
  type SpugPreviewResult,
  type SpugReleaseMonitor,
} from '@/lib/api';
import { isReleaseMonitorActive } from '@/lib/spug';
import { Field, ServiceCard } from '@/components/dialogs/spug-release-preview';
import {
  buildAppConfigTargets,
  defaultVersionSelection,
  isVersionSelectionReady,
  normalizeVersionSelection,
  VersionSelectorFields,
  VersionTargetNotice,
  type DeployVersionSelection,
} from '@/components/dialogs/spug-release-version-selector';
import { SpugReleaseLogsDialog } from '@/components/dialogs/spug-release-logs-dialog';
import { SpugReleaseResult } from '@/components/dialogs/spug-release-result';
import { SpugLogo } from '@/components/SpugLogo';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Badge, EmptyState, ErrorBox, Spinner, Switch } from '@/components/ui/primitives';

function instanceIpSuffix(ip: string): string {
  const parts = ip.trim().split('.');
  return parts.length === 4 ? parts[3] : '';
}

function formatReleaseTimestamp(date = new Date()): string {
  const pad = (value: number) => String(value).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function defaultRequestName(
  timestamp: string,
  instances: Instance[],
  serviceNames: string[]
): string {
  const names = new Set(serviceNames);
  const suffixes = Array.from(
    new Set(
      instances
        .filter(item => names.has(item.serviceName))
        .map(item => instanceIpSuffix(item.ip))
        .filter(Boolean)
    )
  );
  suffixes.sort((left, right) => left.localeCompare(right, undefined, { numeric: true }));
  return suffixes.length ? `${timestamp}-${suffixes.join('-')}` : timestamp;
}

export function SpugReleaseDialog({
  open,
  envId,
  instances,
  onOpenChange,
}: {
  open: boolean;
  envId: number;
  instances: Instance[];
  onOpenChange: (open: boolean) => void;
}) {
  const [releaseTimestamp, setReleaseTimestamp] = useState('');
  const [requestNames, setRequestNames] = useState<Record<string, string>>({});
  const [activeConfigKey, setActiveConfigKey] = useState('');
  const [versionSelections, setVersionSelections] = useState<
    Record<string, DeployVersionSelection>
  >({});
  const [autoExecute, setAutoExecute] = useState(true);
  const [result, setResult] = useState<SpugCreateResult | null>(null);
  const [logsRequestId, setLogsRequestId] = useState(0);
  const openedRef = useRef(false);
  const scrollRef = useRef<HTMLDivElement>(null);
  const queryClient = useQueryClient();

  const instanceKey = useMemo(
    () => instances.map(item => `${item.serviceName}|${item.ip}:${item.port}`).join(','),
    [instances]
  );

  const preview = useQuery({
    queryKey: ['spug-release-preview', envId, instanceKey],
    queryFn: () =>
      api.post<SpugPreviewResult>('/api/spug/release/preview', {
        envId,
        instances,
      }),
    enabled: open && envId > 0 && instances.length > 0,
    retry: false,
    staleTime: 15_000,
  });

  const previewServices = preview.data?.services ?? [];
  const previewWarnings = preview.data?.warnings ?? [];
  const previewExisting = useMemo(() => {
    const seen = new Map<number, SpugExistingRequest>();
    for (const item of preview.data?.existingRequests ?? []) {
      if (!seen.has(item.id)) seen.set(item.id, item);
    }
    return Array.from(seen.values());
  }, [preview.data]);
  const appConfigs = useMemo(() => buildAppConfigTargets(preview.data), [preview.data]);
  const versionConfigs = useMemo(
    () => appConfigs.filter(target => target.versionRequired),
    [appConfigs]
  );
  const activeConfig =
    appConfigs.find(target => String(target.deployId) === activeConfigKey) ?? appConfigs[0];
  const activeConfigId = activeConfig ? String(activeConfig.deployId) : '';
  const activeSelection =
    activeConfig && activeConfig.versionRequired
      ? (versionSelections[activeConfigId] ?? defaultVersionSelection(activeConfig))
      : undefined;
  const nameForConfig = (config: { deployId: number; serviceNames: string[] }) =>
    (
      requestNames[String(config.deployId)] ??
      defaultRequestName(releaseTimestamp, instances, config.serviceNames)
    ).trim();
  const activeName = activeConfig ? nameForConfig(activeConfig) : '';
  const namesReady =
    appConfigs.length > 0 && appConfigs.every(config => nameForConfig(config) !== '');

  const blocked = previewServices.some(service =>
    service.hosts.some(host => host.status !== 'matched')
  );
  const versionReady = versionConfigs.every(target =>
    isVersionSelectionReady(versionSelections[String(target.deployId)])
  );
  const auditBlocked = previewServices.some(service => service.isAudit);
  const effectiveExecute = autoExecute && !auditBlocked;
  const monitorQuery = useQuery({
    queryKey: ['spug-release-batch', result?.batchId],
    queryFn: () => api.get<SpugReleaseMonitor[]>(`/api/spug/release/batch/${result?.batchId}`),
    enabled: open && Boolean(result?.batchId),
    refetchInterval: query => {
      const data = query.state.data as SpugReleaseMonitor[] | undefined;
      if (!data?.length) return false;
      if (!data.some(isReleaseMonitorActive)) return false;
      return Math.max(1, data[0]?.pollIntervalSec || 3) * 1000;
    },
  });
  const monitors = useMemo(() => {
    const map = new Map<number, SpugReleaseMonitor>();
    for (const item of monitorQuery.data ?? []) map.set(item.requestId, item);
    return map;
  }, [monitorQuery.data]);

  useEffect(() => {
    if (!open) {
      openedRef.current = false;
      setResult(null);
      setLogsRequestId(0);
      return;
    }
    if (openedRef.current) return;
    openedRef.current = true;
    setReleaseTimestamp(formatReleaseTimestamp());
    setRequestNames({});
    setActiveConfigKey('');
    setVersionSelections({});
    setAutoExecute(true);
    setResult(null);
    setLogsRequestId(0);
  }, [open, instances]);

  useEffect(() => {
    if (!open || appConfigs.length === 0) return;
    if (!appConfigs.some(target => String(target.deployId) === activeConfigKey)) {
      setActiveConfigKey(String(appConfigs[0].deployId));
    }
  }, [activeConfigKey, appConfigs, open]);

  useEffect(() => {
    if (!open) return;
    setVersionSelections(previous => {
      const next: Record<string, DeployVersionSelection> = {};
      let changed = Object.keys(previous).length !== versionConfigs.length;
      for (const target of versionConfigs) {
        const key = String(target.deployId);
        const existing = previous[key];
        const selection = existing
          ? normalizeVersionSelection(target, existing)
          : defaultVersionSelection(target);
        next[key] = selection;
        if (selection !== existing) changed = true;
      }
      return changed ? next : previous;
    });
  }, [open, versionConfigs]);

  const create = useMutation({
    mutationFn: () => {
      const deployVersions: Record<string, SpugDeployVersion> = Object.fromEntries(
        versionConfigs.map(target => {
          const selection =
            versionSelections[String(target.deployId)] ?? defaultVersionSelection(target);
          return [
            String(target.deployId),
            selection.mode === 'tag'
              ? { branch: '', commit: '', tag: selection.tag.trim(), repositoryId: 0 }
              : { branch: selection.branch, commit: selection.commit, tag: '', repositoryId: 0 },
          ];
        })
      );
      const primaryTarget = versionConfigs.length === 1 ? versionConfigs[0] : undefined;
      const primarySelection = primaryTarget
        ? (versionSelections[String(primaryTarget.deployId)] ??
          defaultVersionSelection(primaryTarget))
        : undefined;
      const deployNames: Record<string, string> = Object.fromEntries(
        appConfigs.map(config => [String(config.deployId), nameForConfig(config)])
      );
      return api.post<SpugCreateResult>('/api/spug/release', {
        envId,
        instances,
        name: appConfigs.length > 0 ? nameForConfig(appConfigs[0]) : '',
        deployNames,
        branch: primarySelection?.mode === 'branch' ? primarySelection.branch : '',
        commit: primarySelection?.mode === 'branch' ? primarySelection.commit : '',
        tag: primarySelection?.mode === 'tag' ? primarySelection.tag.trim() : '',
        deployVersions,
        execute: effectiveExecute,
      });
    },
    onSuccess: data => {
      setResult(data);
      toast.success(
        data.monitors?.length
          ? 'Spug 发布申请已创建并开始自动发布'
          : data.autoExecuteBlocked
            ? 'Spug 发布申请已创建，需审核通过后再发布'
            : 'Spug 发布申请已创建'
      );
    },
    onError: error => toast.error((error as Error).message),
  });
  const refreshVersions = useMutation({
    mutationFn: () =>
      api.post<SpugPreviewResult>('/api/spug/release/preview', {
        envId,
        instances,
        refreshVersions: true,
      }),
    onSuccess: data => {
      const errorEntries = Object.entries(data.versionErrors ?? {});
      if (errorEntries.length > 0) {
        const [deployId, error] = errorEntries[0];
        const service = data.services.find(item => String(item.deployId) === deployId);
        toast.error(
          `刷新版本失败：${service?.deployName ?? `发布配置 #${deployId}`}：${error}`
        );
        return;
      }
      queryClient.setQueryData(['spug-release-preview', envId, instanceKey], data);
      toast.success('版本列表已刷新');
    },
    onError: error => toast.error((error as Error).message),
  });
  const retry = useMutation({
    mutationFn: (requestId: number) => api.post(`/api/spug/release/${requestId}/retry`),
    onSuccess: () => {
      toast.success('已按补偿模式重新执行发布');
      void queryClient.invalidateQueries({ queryKey: ['spug-release-batch'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  useEffect(() => {
    if (!result) return;
    const node = scrollRef.current;
    if (!node) return;
    node.scrollTo({ top: node.scrollHeight, behavior: 'smooth' });
  }, [result]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="h-[min(720px,88vh)] max-w-[1000px]">
        <DialogHeader className="shrink-0">
          <div className="flex items-center gap-2">
            <SpugLogo size={20} className="text-[var(--ns-accent-strong)]" />
            <DialogTitle>Spug 发布联动</DialogTitle>
            {preview.data?.versionInfo.family ? (
              <Badge tone="blue">{preview.data.versionInfo.family}</Badge>
            ) : null}
          </div>
          <DialogDescription>
            将本次选中实例匹配到 Spug 主机，创建只包含这一批主机的发布申请，可按开关自动执行发布
          </DialogDescription>
        </DialogHeader>
        <DialogBody
          ref={scrollRef}
          className="ns-scroll-visible min-h-0 flex-1 overflow-y-auto"
        >
          {preview.error ? (
            <ErrorBox message={(preview.error as Error).message} />
          ) : preview.isLoading ? (
            <div className="flex h-full items-center justify-center gap-2 text-sm text-[var(--ns-text-muted)]">
              <Spinner /> 正在匹配 Spug 应用、发布配置与主机
            </div>
          ) : !previewServices.length ? (
            <EmptyState
              title="没有可发布的匹配结果"
              description="请先检查环境是否绑定 Spug 应用，以及服务是否绑定发布配置"
            />
          ) : (
            <>
              <div className="flex h-full min-h-0 flex-col gap-4">
                {appConfigs.length > 1 ? (
                <div
                  role="tablist"
                  aria-label="应用配置"
                  className="ns-scroll-visible flex shrink-0 gap-2 overflow-x-auto border-b border-[var(--ns-border)] pb-3"
                >
                  {appConfigs.map(target => {
                    const key = String(target.deployId);
                    const active = key === activeConfigId;
                    const ready =
                      !target.versionRequired ||
                      isVersionSelectionReady(versionSelections[key]);
                    return (
                      <button
                        key={key}
                        type="button"
                        role="tab"
                        aria-selected={active}
                        onClick={() => setActiveConfigKey(key)}
                        className={`inline-flex shrink-0 cursor-pointer items-center gap-2 rounded-lg border px-3 py-2 text-sm transition-colors ${
                          active
                            ? 'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)] font-medium text-[var(--ns-accent-strong)]'
                            : 'border-[var(--ns-border)] bg-[var(--ns-surface-soft)] text-[var(--ns-text-muted)] hover:border-[var(--ns-accent)]/50 hover:text-[var(--ns-text)]'
                        }`}
                      >
                        <span>{target.appName}</span>
                        {target.versionRequired ? (
                          ready ? (
                            <span className="rounded-full bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-[var(--ns-success)]">
                              已选版本
                            </span>
                          ) : (
                            <span className="rounded-full bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-[var(--ns-warning)]">
                              待选版本
                            </span>
                          )
                        ) : null}
                      </button>
                    );
                  })}
                </div>
              ) : null}
                <div className="ns-scroll-visible min-h-0 flex-1 space-y-3 overflow-y-auto overscroll-contain pr-2">
                {blocked ? (
                  <div className="flex items-start gap-2 rounded-xl border border-red-500/25 bg-red-500/10 px-4 py-3 text-sm text-[var(--ns-danger)]">
                    <TriangleAlert size={16} className="mt-0.5 shrink-0" />
                    存在冲突、未匹配或不在发布配置主机池中的实例，处理完成前不能创建发布申请
                  </div>
                ) : null}
                {previewWarnings.length ? (
                  <div className="rounded-xl border border-amber-500/25 bg-amber-500/10 px-4 py-3 text-xs text-[var(--ns-warning)]">
                    {previewWarnings.map((warning, index) => (
                      <p key={`${warning}-${index}`}>{warning}</p>
                    ))}
                  </div>
                ) : null}
                {previewExisting.length ? (
                  <div className="rounded-xl border border-[var(--ns-border)] bg-[var(--ns-surface-soft)] px-4 py-3 text-xs text-[var(--ns-text-muted)]">
                    已存在相同主机范围的待审核或待发布申请（当前不会自动复用）：
                    {previewExisting.map(item => (
                      <span key={item.id} className="ml-2">
                        #{item.id} · {item.name}
                      </span>
                    ))}
                  </div>
                ) : null}
                {(activeConfig?.services ?? []).map(service => (
                  <ServiceCard key={service.serviceName} service={service} />
                ))}
              </div>

              <div className="mt-auto grid shrink-0 gap-3 rounded-xl border border-[var(--ns-border)] p-4 sm:grid-cols-2">
                <Field label="申请标题" required>
                  <Input
                    value={activeName}
                    maxLength={100}
                    onChange={event =>
                      setRequestNames(previous => ({
                        ...previous,
                        [activeConfigId]: event.target.value,
                      }))
                    }
                  />
                </Field>
                {activeConfig && activeConfig.versionRequired && activeSelection ? (
                  <>
                    <VersionSelectorFields
                      target={activeConfig}
                      selection={activeSelection}
                      onChange={next =>
                        setVersionSelections(previous => ({
                          ...previous,
                          [activeConfigId]: next,
                        }))
                      }
                    />
                    <VersionTargetNotice
                      target={activeConfig}
                      loading={preview.isFetching}
                      onReload={() => void preview.refetch()}
                      className="sm:col-span-2"
                    />
                  </>
                ) : (
                  <Field label="版本">
                    <span className="text-sm text-[var(--ns-text-muted)]">
                      当前发布配置为自定义发布，无需选择版本
                    </span>
                  </Field>
                )}
                <Field label="自动执行">
                  <div className="flex items-start gap-3 pt-1.5">
                    <Switch
                      checked={effectiveExecute}
                      onChange={setAutoExecute}
                      disabled={auditBlocked}
                      label="创建后自动执行发布（首次全量）"
                    />
                    <span className="text-xs leading-5 text-[var(--ns-text-muted)]">
                      {auditBlocked
                        ? '含需审核发布配置，创建后需审核通过再发布'
                        : '首次使用全量发布，失败后可补偿重试，仅重试失败主机'}
                    </span>
                  </div>
                </Field>
                </div>
              </div>

              {result ? (
                <div className="mt-4 shrink-0">
                  <SpugReleaseResult
                    result={result}
                    monitors={monitors}
                    refreshing={monitorQuery.isFetching}
                    retrying={retry.isPending}
                    onOpenLogs={setLogsRequestId}
                    onRetry={requestId => retry.mutate(requestId)}
                  />
                </div>
              ) : null}
            </>
          )}
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            关闭
          </Button>
          {versionConfigs.length > 0 ? (
            <Button
              variant="outline"
              className="ns-btn-success-soft"
              onClick={() => refreshVersions.mutate()}
              disabled={
                refreshVersions.isPending ||
                preview.isFetching ||
                create.isPending ||
                !preview.data ||
                Boolean(preview.error)
              }
            >
              {refreshVersions.isPending ? <Spinner /> : <RefreshCw />}
              {refreshVersions.isPending ? '刷新中' : '刷新版本'}
            </Button>
          ) : null}
          <Button
            onClick={() => create.mutate()}
            disabled={
              create.isPending ||
              refreshVersions.isPending ||
              Boolean(result) ||
              blocked ||
              !versionReady ||
              !namesReady ||
              preview.isLoading ||
              !preview.data?.services.length ||
              Boolean(preview.error)
            }
          >
            {create.isPending ? <Spinner /> : <Rocket />}
            {effectiveExecute ? '创建并自动发布' : '创建发布申请'}
          </Button>
        </DialogFooter>
      </DialogContent>
      <SpugReleaseLogsDialog
        open={logsRequestId > 0}
        requestId={logsRequestId}
        onOpenChange={next => {
          if (!next) setLogsRequestId(0);
        }}
        onBack={() => setLogsRequestId(0)}
        onBackground={() => {
          setLogsRequestId(0);
          onOpenChange(false);
        }}
      />
    </Dialog>
  );
}

