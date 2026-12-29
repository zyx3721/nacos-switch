import { useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { RefreshCw, Rocket, TriangleAlert } from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  type Instance,
  type SpugCreateResult,
  type SpugExistingRequest,
  type SpugPreviewResult,
  type SpugReleaseMonitor,
} from '@/lib/api';
import { isReleaseMonitorActive } from '@/lib/spug';
import { Field, ServiceCard } from '@/components/dialogs/spug-release-preview';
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
import { Input, Select } from '@/components/ui/input';
import { OptionCombobox } from '@/components/ui/option-combobox';
import { Badge, EmptyState, ErrorBox, Spinner, Switch } from '@/components/ui/primitives';

type VersionMode = 'branch' | 'tag';

function instanceIpSuffix(ip: string): string {
  const parts = ip.trim().split('.');
  return parts.length === 4 ? parts[3] : '';
}

function formatReleaseName(instances: Instance[], date = new Date()): string {
  const pad = (value: number) => String(value).padStart(2, '0');
  const stamp = `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
  const suffixes = Array.from(
    new Set(instances.map(item => instanceIpSuffix(item.ip)).filter(Boolean))
  );
  suffixes.sort((left, right) => left.localeCompare(right, undefined, { numeric: true }));
  return suffixes.length ? `${stamp}-${suffixes.join('-')}` : stamp;
}

function formatCommitTime(value: string): string {
  const text = (value || '').trim().replace('T', ' ');
  return text ? text.slice(0, 16) : '';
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
  const [name, setName] = useState('');
  const [versionMode, setVersionMode] = useState<VersionMode>('branch');
  const [branch, setBranch] = useState('');
  const [commit, setCommit] = useState('');
  const [tag, setTag] = useState('');
  const [autoExecute, setAutoExecute] = useState(true);
  const [result, setResult] = useState<SpugCreateResult | null>(null);
  const [logsRequestId, setLogsRequestId] = useState(0);
  const openedRef = useRef(false);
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

  const versionServices = useMemo(
    () => (preview.data?.services ?? []).filter(service => service.versionRequired),
    [preview.data]
  );
  const previewServices = preview.data?.services ?? [];
  const previewWarnings = preview.data?.warnings ?? [];
  const previewExisting = useMemo(() => {
    const seen = new Map<number, SpugExistingRequest>();
    for (const item of preview.data?.existingRequests ?? []) {
      if (!seen.has(item.id)) seen.set(item.id, item);
    }
    return Array.from(seen.values());
  }, [preview.data]);

  const branchOptions = useMemo(() => {
    const names = new Set<string>();
    for (const service of versionServices) {
      const versions = preview.data?.versions[String(service.deployId)];
      for (const name of Object.keys(versions?.branches ?? {})) names.add(name);
    }
    return Array.from(names);
  }, [preview.data, versionServices]);

  const firstVersions = versionServices.length
    ? preview.data?.versions[String(versionServices[0].deployId)]
    : undefined;
  const commitSource = useMemo(
    () => (branch ? (firstVersions?.branches[branch] ?? []) : []),
    [branch, firstVersions]
  );
  const tagOptions = useMemo(() => {
    const names = new Set<string>();
    for (const service of versionServices) {
      const versions = preview.data?.versions[String(service.deployId)];
      for (const name of Object.keys(versions?.tags ?? {})) names.add(name);
    }
    return Array.from(names);
  }, [preview.data, versionServices]);
  const branchSelectOptions = useMemo(
    () => branchOptions.map(name => ({ value: name, label: name })),
    [branchOptions]
  );
  const commitSelectOptions = useMemo(
    () =>
      commitSource.map(item => {
        const lines = (item.message || '').trim().split(/\r?\n/);
        const title = (lines[0] ?? '').trim();
        const rest = lines.slice(1).join(' ').replace(/\s+/g, ' ').trim();
        const shortId = item.id.slice(0, 8);
        const author = item.author || '';
        const label = [shortId, author, title].filter(Boolean).join(' · ');
        const tooltip = [title ? `${shortId} · ${title}` : shortId, author, rest]
          .filter(Boolean)
          .join('\n');
        return { value: item.id, label, hint: formatCommitTime(item.date), tooltip };
      }),
    [commitSource]
  );
  const tagSelectOptions = useMemo(
    () => tagOptions.map(name => ({ value: name, label: name })),
    [tagOptions]
  );
  const versionError = useMemo(() => {
    for (const service of versionServices) {
      const error = preview.data?.versionErrors?.[String(service.deployId)];
      if (error) return { serviceName: service.serviceName, error };
    }
    return null;
  }, [preview.data, versionServices]);
  const versionsEmpty =
    versionServices.length > 0 &&
    !versionError &&
    branchOptions.length === 0 &&
    tagOptions.length === 0;

  const blocked = previewServices.some(service =>
    service.hosts.some(host => host.status !== 'matched')
  );
  const versionReady =
    versionServices.length === 0 ||
    (versionMode === 'branch' ? Boolean(branch && commit) : Boolean(tag.trim()));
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
    setName(formatReleaseName(instances));
    setVersionMode('branch');
    setBranch('');
    setCommit('');
    setTag('');
    setAutoExecute(true);
    setResult(null);
    setLogsRequestId(0);
  }, [open, instances]);

  useEffect(() => {
    if (!branch && branchOptions.length > 0) {
      const preferred = branchOptions.find(name => name.toLowerCase() === 'v1.0.0');
      setBranch(preferred ?? branchOptions[0]);
    }
  }, [branch, branchOptions]);

  const create = useMutation({
    mutationFn: () =>
      api.post<SpugCreateResult>('/api/spug/release', {
        envId,
        instances,
        name,
        branch: versionMode === 'branch' ? branch : '',
        commit: versionMode === 'branch' ? commit : '',
        tag: versionMode === 'tag' ? tag.trim() : '',
        execute: effectiveExecute,
      }),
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
      const errors = Object.values(data.versionErrors ?? {});
      if (errors.length > 0) {
        toast.error(`${versionMode === 'tag' ? '刷新标签' : '刷新提交'}失败：${errors[0]}`);
        return;
      }
      queryClient.setQueryData(['spug-release-preview', envId, instanceKey], data);
      const nextServices = data.services.filter(service => service.versionRequired);
      const nextVersions = nextServices.length
        ? data.versions[String(nextServices[0].deployId)]
        : undefined;
      const nextBranches = nextVersions?.branches ?? {};
      if (branch && !(branch in nextBranches)) {
        setBranch('');
        setCommit('');
      } else if (
        branch &&
        commit &&
        !(nextBranches[branch] ?? []).some(item => item.id === commit)
      ) {
        setCommit('');
      }
      toast.success(versionMode === 'tag' ? '标签列表已刷新' : '提交列表已刷新');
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

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[1000px]">
        <DialogHeader>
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
        <DialogBody className="flex min-h-[320px] flex-col space-y-4">
          {preview.error ? (
            <ErrorBox message={(preview.error as Error).message} />
          ) : preview.isLoading ? (
            <div className="flex flex-1 items-center justify-center gap-2 text-sm text-[var(--ns-text-muted)]">
              <Spinner /> 正在匹配 Spug 应用、发布配置与主机
            </div>
          ) : !previewServices.length ? (
            <EmptyState
              title="没有可发布的匹配结果"
              description="请先检查环境是否绑定 Spug 应用，以及服务是否绑定发布配置"
            />
          ) : (
            <>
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
              <div className="ns-scroll-visible max-h-[40vh] space-y-3 overflow-y-auto overscroll-contain pr-2">
                {previewServices.map(service => (
                  <ServiceCard key={service.serviceName} service={service} />
                ))}
              </div>

              <div className="grid gap-3 rounded-xl border border-[var(--ns-border)] p-4 sm:grid-cols-2">
                <Field label="申请标题" required>
                  <Input
                    value={name}
                    maxLength={100}
                    onChange={event => setName(event.target.value)}
                  />
                </Field>
                {versionServices.length > 0 ? (
                  <>
                    <Field label="版本方式">
                      <Select
                        value={versionMode}
                        onChange={event => {
                          setVersionMode(event.target.value as VersionMode);
                          setCommit('');
                          setTag('');
                        }}
                      >
                        <option value="branch">分支与提交</option>
                        <option value="tag">标签</option>
                      </Select>
                    </Field>
                    {versionMode === 'branch' ? (
                      <>
                        <Field label="分支" required>
                          <OptionCombobox
                            value={branch}
                            options={branchSelectOptions}
                            onChange={next => {
                              setBranch(next);
                              setCommit('');
                            }}
                            placeholder="搜索或选择分支"
                            ariaLabel="分支"
                            emptyText="没有匹配的分支"
                          />
                        </Field>
                        <Field label="提交" required>
                          <OptionCombobox
                            value={commit}
                            options={commitSelectOptions}
                            onChange={setCommit}
                            placeholder="搜索或选择提交"
                            ariaLabel="提交"
                            emptyText="没有匹配的提交"
                            disabled={!branch}
                          />
                        </Field>
                      </>
                    ) : (
                      <Field label="标签" required>
                        <OptionCombobox
                          value={tag}
                          options={tagSelectOptions}
                          onChange={setTag}
                          placeholder="输入或选择标签"
                          ariaLabel="标签"
                          emptyText="没有匹配的标签"
                          allowCustom
                        />
                      </Field>
                    )}
                    {versionServices.length > 1 ? (
                      <p className="text-xs text-[var(--ns-text-muted)] sm:col-span-2">
                        本次涉及多个常规发布配置，分支与提交会应用到全部申请，请确认版本一致
                      </p>
                    ) : null}
                    {versionError ? (
                      <div className="flex flex-wrap items-center gap-2 rounded-lg border border-red-500/25 bg-red-500/10 px-3 py-2 text-xs text-[var(--ns-danger)] sm:col-span-2">
                        <span>
                          服务 {versionError.serviceName} 的版本列表加载失败：
                          {versionError.error}
                        </span>
                        <button
                          type="button"
                          className="cursor-pointer underline underline-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
                          disabled={preview.isFetching}
                          onClick={() => void preview.refetch()}
                        >
                          {preview.isFetching ? '重新加载中' : '重新加载'}
                        </button>
                      </div>
                    ) : versionsEmpty ? (
                      <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--ns-warning)] sm:col-span-2">
                        <span>当前发布配置未返回分支或标签，请到 Spug 确认仓库状态</span>
                        <button
                          type="button"
                          className="cursor-pointer underline underline-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
                          disabled={preview.isFetching}
                          onClick={() => void preview.refetch()}
                        >
                          {preview.isFetching ? '重新加载中' : '重新加载'}
                        </button>
                      </div>
                    ) : null}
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

              {result ? (
                <SpugReleaseResult
                  result={result}
                  monitors={monitors}
                  refreshing={monitorQuery.isFetching}
                  retrying={retry.isPending}
                  onOpenLogs={setLogsRequestId}
                  onRetry={requestId => retry.mutate(requestId)}
                />
              ) : null}
            </>
          )}
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            关闭
          </Button>
          {versionServices.length > 0 ? (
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
              {refreshVersions.isPending
                ? '刷新中'
                : versionMode === 'tag'
                  ? '刷新标签'
                  : '刷新提交'}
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
              !name.trim() ||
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

