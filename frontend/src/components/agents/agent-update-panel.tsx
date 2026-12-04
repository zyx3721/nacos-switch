import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  Copy,
  FileUp,
  Info,
  Loader2,
  RefreshCcw,
  Rocket,
  Timer,
  Trash2,
  UploadCloud,
  X,
} from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  type Agent,
  type AgentBinary,
  type AgentPushResponse,
  type AgentPushResult,
} from '@/lib/api';
import { cn, formatBytes, formatTime } from '@/lib/utils';
import { copyText } from '@/lib/clipboard';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Spinner } from '@/components/ui/primitives';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';

type Arch = 'amd64' | 'arm64';

const archTabs: Array<{ id: Arch; label: string; short: string; hint: string }> = [
  { id: 'amd64', label: 'Linux / amd64', short: 'amd64', hint: 'x86_64 服务器' },
  { id: 'arm64', label: 'Linux / arm64', short: 'arm64', hint: 'ARM64 服务器' },
];

type PushOutcome = 'idle' | 'pending' | 'success' | 'failed';
type PushTone = 'green' | 'slate' | 'red' | 'amber';
type PushResultRow = AgentPushResult & { restarted: boolean; latestVersion: string };

type PushPollState = {
  active: boolean;
  nextCheckAt: number | null;
  rounds: number;
  checking: boolean;
};

const idlePoll: PushPollState = { active: false, nextCheckAt: null, rounds: 0, checking: false };

const pushToneClass: Record<PushTone, string> = {
  green: 'border-emerald-500/25 bg-emerald-500/10 text-[var(--ns-success)]',
  slate: 'border-[var(--ns-border)] bg-transparent text-[var(--ns-text-muted)]',
  red: 'border-red-500/25 bg-red-500/10 text-[var(--ns-danger)]',
  amber: 'border-amber-500/25 bg-amber-500/10 text-[var(--ns-warning)]',
};

function pushRowDisplay(row: PushResultRow, outcome: PushOutcome) {
  if (row.status === 'skipped') {
    return {
      tone: 'slate' as PushTone,
      label: '已跳过',
      description: row.message || '未找到匹配的安装包，已跳过',
    };
  }
  if (row.status === 'failed') {
    return {
      tone: 'red' as PushTone,
      label: '失败',
      description: row.message || '下发失败',
    };
  }
  if (row.restarted) {
    return {
      tone: 'green' as PushTone,
      label: '已上报',
      description: `已重启至 v${row.targetVersion}`,
    };
  }
  if (outcome === 'failed') {
    return {
      tone: 'red' as PushTone,
      label: '失败',
      description: '未见重启后的上报，请检查 Agent 日志',
    };
  }
  return {
    tone: 'amber' as PushTone,
    label: '已下发',
    description:
      row.targetVersion && row.agentVersion === row.targetVersion
        ? `已下发，等待重启（当前已是 v${row.targetVersion}，将原地重启）`
        : '已下发，等待重启',
  };
}

function PushPollBadge({ outcome, poll }: { outcome: PushOutcome; poll: PushPollState }) {
  const [, setTick] = useState(0);
  useEffect(() => {
    if (outcome !== 'pending' || !poll.active || poll.checking) return;
    const timer = window.setInterval(() => setTick(value => value + 1), 1000);
    return () => window.clearInterval(timer);
  }, [outcome, poll.active, poll.checking]);
  if (outcome === 'idle') return null;
  const base = 'inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-[11px]';
  if (outcome === 'success') {
    return (
      <span className={`${base} ${pushToneClass.green}`}>
        <CheckCircle2 className="h-3 w-3" />
        已获取最终状态
      </span>
    );
  }
  if (outcome === 'failed') {
    return (
      <span className={`${base} ${pushToneClass.red}`}>
        <AlertCircle className="h-3 w-3" />
        {poll.rounds > 0 ? '复查超时，已停止等待' : '未触发复查'}
      </span>
    );
  }
  if (poll.checking) {
    return (
      <span className={`${base} ${pushToneClass.amber}`}>
        <Loader2 className="h-3 w-3 animate-spin" />
        正在复查主机版本
      </span>
    );
  }
  if (!poll.active) return null;
  const secondsLeft = poll.nextCheckAt
    ? Math.min(3, Math.max(1, Math.ceil((poll.nextCheckAt - Date.now()) / 1000)))
    : 1;
  const countdown = `${secondsLeft} 秒后`;
  return (
    <span className={`${base} ${pushToneClass.amber}`}>
      <Timer className="h-3 w-3" />
      {poll.rounds === 0
        ? `等待重启结果 · ${countdown}自动复查`
        : `尚未获取最终状态 · ${countdown}第 ${poll.rounds + 1} 次复查`}
    </span>
  );
}

export function AgentUpdatePanel() {
  const queryClient = useQueryClient();
  const fileInput = useRef<HTMLInputElement>(null);
  const [arch, setArch] = useState<Arch>('amd64');
  const [file, setFile] = useState<File | null>(null);
  const [version, setVersion] = useState('');
  const [deletingBinary, setDeletingBinary] = useState<AgentBinary | null>(null);
  const [all, setAll] = useState(true);
  const [ips, setIps] = useState('');
  const [pushResult, setPushResult] = useState<AgentPushResponse | null>(null);
  const [pushOutcome, setPushOutcome] = useState<PushOutcome>('idle');
  const [poll, setPoll] = useState<PushPollState>(idlePoll);
  const [reportedIds, setReportedIds] = useState<number[]>([]);
  const baselineRef = useRef<Record<number, { version: string; lastSeenAt: string }>>({});
  const pollTimerRef = useRef<number | null>(null);

  const binaries = useQuery({
    queryKey: ['agent-binaries'],
    queryFn: () => api.get<AgentBinary[]>('/api/agents/binaries'),
  });
  const agents = useQuery({
    queryKey: ['agents'],
    queryFn: () => api.get<Agent[]>('/api/agents'),
    refetchInterval: 15000,
  });
  const agentsRefetchRef = useRef(agents.refetch);
  agentsRefetchRef.current = agents.refetch;

  const uploadMutation = useMutation({
    mutationFn: async () => {
      if (!file) throw new Error('请选择要上传的二进制文件');
      const form = new FormData();
      form.set('file', file);
      form.set('platform', 'linux');
      form.set('version', version.trim());
      return api.upload<AgentBinary>('/api/agents/binaries', form);
    },
    onSuccess: item => {
      toast.success(`Linux ${item.arch} 已上传：v${item.version}`);
      if (item.arch === 'amd64' || item.arch === 'arm64') setArch(item.arch);
      setFile(null);
      setVersion('');
      if (fileInput.current) fileInput.current.value = '';
      void queryClient.invalidateQueries({ queryKey: ['agent-binaries'] });
      void queryClient.invalidateQueries({ queryKey: ['agents'] });
    },
    onError: error => toast.error(`上传 Agent 二进制失败：${(error as Error).message}`),
  });

  const deleteBinaryMutation = useMutation({
    mutationFn: (id: number) => api.del(`/api/agents/binaries/${id}`),
    onSuccess: () => {
      toast.success('托管二进制已删除');
      setDeletingBinary(null);
      void queryClient.invalidateQueries({ queryKey: ['agent-binaries'] });
      void queryClient.invalidateQueries({ queryKey: ['agents'] });
    },
    onError: error => toast.error(`删除托管二进制失败：${(error as Error).message}`),
  });

  const pushMutation = useMutation({
    mutationFn: () =>
      api.post<AgentPushResponse>('/api/agents/push', { arch, all, ips: all ? '' : ips.trim() }),
    onMutate: () => {
      setPushResult(null);
      setPushOutcome('idle');
      setPoll(idlePoll);
      setReportedIds([]);
    },
    onSuccess: result => {
      const current = agents.data ?? [];
      baselineRef.current = Object.fromEntries(
        result.results.map(item => {
          const agent = current.find(entry => entry.id === item.agentId);
          return [
            item.agentId,
            {
              version: agent?.version || item.agentVersion,
              lastSeenAt: agent?.lastSeenAt ?? '',
            },
          ];
        })
      );
      setReportedIds([]);
      setPushResult(result);
      const pending = result.results.filter(item => item.status === 'pushed' && item.targetVersion);
      if (pending.length === 0) {
        setPushOutcome(result.pushed === 0 ? 'idle' : 'success');
        setPoll(idlePoll);
      } else {
        setPushOutcome('pending');
        setPoll({ active: true, nextCheckAt: Date.now() + 3000, rounds: 0, checking: false });
      }
      if (result.total === 0) {
        toast.warning('推送完成：没有匹配的目标主机');
      } else if (result.pushed === 0 && result.failed === 0) {
        toast.warning(`推送完成：${result.skipped} 台主机已跳过，未下发更新`);
      } else if (result.pushed === 0) {
        toast.error(`推送完成：${result.total} 台主机均未下发`);
      } else if (result.failed > 0) {
        toast.warning(
          `推送完成：已下发 ${result.pushed}，已跳过 ${result.skipped}，失败 ${result.failed}`
        );
      } else if (result.skipped > 0) {
        toast.success(`推送完成：已下发 ${result.pushed}，已跳过 ${result.skipped}`);
      } else {
        toast.success(`推送完成：${result.total} 台主机已下发，等待重启`);
      }
      void queryClient.invalidateQueries({ queryKey: ['agents'] });
    },
    onError: error => toast.error(`推送 Agent 更新失败：${(error as Error).message}`),
  });

  useEffect(() => {
    if (!pushResult) return;
    const pending = pushResult.results.filter(
      item => item.status === 'pushed' && item.targetVersion
    );
    if (pending.length === 0) return;
    let cancelled = false;
    let round = 0;
    const startedAt = Date.now();
    const tick = async () => {
      setPoll(previous => ({ ...previous, checking: true, nextCheckAt: null }));
      let list: Agent[] = [];
      try {
        const result = await agentsRefetchRef.current();
        list = result.data ?? [];
      } catch {
        list = [];
      }
      if (cancelled) return;
      const doneIds = pending
        .filter(item => {
          const agent = list.find(entry => entry.id === item.agentId);
          if (!agent || agent.version !== item.targetVersion) return false;
          const baseline = baselineRef.current[item.agentId];
          if (baseline && baseline.version === item.targetVersion) {
            return agent.lastSeenAt !== baseline.lastSeenAt;
          }
          return true;
        })
        .map(item => item.agentId);
      if (doneIds.length > 0) {
        setReportedIds(previous => Array.from(new Set([...previous, ...doneIds])));
      }
      round += 1;
      if (doneIds.length === pending.length) {
        setPushOutcome('success');
        setPoll({ active: false, nextCheckAt: null, rounds: round, checking: false });
        return;
      }
      if (Date.now() - startedAt >= 60000) {
        setPushOutcome('failed');
        setPoll({ active: false, nextCheckAt: null, rounds: round, checking: false });
        return;
      }
      setPoll({ active: true, nextCheckAt: Date.now() + 3000, rounds: round, checking: false });
      pollTimerRef.current = window.setTimeout(tick, 3000);
    };
    pollTimerRef.current = window.setTimeout(tick, 3000);
    return () => {
      cancelled = true;
      if (pollTimerRef.current !== null) {
        window.clearTimeout(pollTimerRef.current);
        pollTimerRef.current = null;
      }
    };
  }, [pushResult]);

  const rows = (binaries.data ?? [])
    .filter(item => item.platform === 'linux' && item.arch === arch)
    .sort((left, right) => right.id - left.id);
  const latest = rows[0];
  const pushRows: PushResultRow[] = (pushResult?.results ?? []).map(item => {
    const agent = (agents.data ?? []).find(entry => entry.id === item.agentId);
    const latestVersion = agent?.version || item.agentVersion;
    const restarted = Boolean(
      item.status === 'pushed' &&
      item.targetVersion &&
      reportedIds.includes(item.agentId) &&
      latestVersion === item.targetVersion
    );
    return { ...item, latestVersion, restarted };
  });
  const reportedCount = pushRows.filter(item => item.restarted).length;
  const skippedCount = pushRows.filter(item => item.status === 'skipped').length;
  const allReported = pushRows.length > 0 && reportedCount === pushRows.length;
  const reportedTone: PushTone = allReported ? 'green' : pushOutcome === 'failed' ? 'red' : 'amber';
  const targetAgents = (agents.data ?? []).filter(item => item.arch === arch);
  const onlineTargets = targetAgents.filter(item => item.online).length;
  const noTargets = targetAgents.length === 0;

  const latestFor = (value: Arch) =>
    (binaries.data ?? []).find(item => item.platform === 'linux' && item.arch === value);
  const hostedSlots = archTabs.filter(item => Boolean(latestFor(item.id))).length;

  const refreshList = async () => {
    const result = await binaries.refetch();
    void agents.refetch();
    if (!result.error) toast.success('清单已刷新');
  };

  const push = () => {
    if (!latest) {
      toast.error('该架构尚未上传二进制，上传后才能推送');
      return;
    }
    if (noTargets) {
      toast.error('该架构暂无已登记 Agent，接入后再推送');
      return;
    }
    if (!all && !ips.trim()) {
      toast.error('请输入目标主机 IP，或选择全部主机');
      return;
    }
    pushMutation.mutate();
  };

  const pickFile = () => fileInput.current?.click();

  const selectArch = (value: Arch) => {
    if (value === arch) return;
    setArch(value);
    setFile(null);
    setVersion('');
    setPushResult(null);
    if (fileInput.current) fileInput.current.value = '';
  };

  const clearFile = () => {
    setFile(null);
    if (fileInput.current) fileInput.current.value = '';
  };

  const copySHA = async (value: string) => {
    if (await copyText(value)) {
      toast.success('SHA-256 已复制');
      return;
    }
    toast.error('复制失败，请手动选择');
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-1 items-start gap-3">
          <span className="grid h-10 w-10 shrink-0 place-items-center rounded-xl border border-blue-400/25 bg-blue-500/10 text-[var(--ns-accent-strong)]">
            <UploadCloud className="h-5 w-5" aria-hidden="true" />
          </span>
          <div className="min-w-0">
            <h2 className="text-base font-semibold text-[var(--ns-text)]">Agent 自动更新</h2>
            <p className="mt-1 max-w-3xl text-xs leading-5 text-[var(--ns-text-muted)]">
              统一托管 Linux amd64 / arm64 二进制，上传后可向对应架构平台在线 Agent 推送；Agent
              会自行下载、校验 SHA-256 并重启
            </p>
          </div>
        </div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="shrink-0"
          disabled={binaries.isFetching}
          onClick={() => void refreshList()}
        >
          <RefreshCcw className={binaries.isFetching ? 'animate-spin' : ''} />
          刷新清单
        </Button>
      </div>

      {binaries.error ? (
        <div className="rounded-lg border border-rose-500/25 bg-rose-500/10 px-3 py-2 text-[11px] text-[var(--ns-danger)]">
          读取二进制失败：{(binaries.error as Error).message}
        </div>
      ) : null}
      {agents.error ? (
        <div className="rounded-lg border border-rose-500/25 bg-rose-500/10 px-3 py-2 text-[11px] text-[var(--ns-danger)]">
          读取 Agent 统计失败：{(agents.error as Error).message}
        </div>
      ) : null}

      <section className="overflow-hidden rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)]">
        <div
          className="flex flex-wrap items-start justify-between gap-3 border-b px-4 py-3.5"
          style={{ borderColor: 'var(--ns-border)' }}
        >
          <SectionHeading
            step="01"
            title="上传托管"
            description="服务端按平台校验 ELF 文件类型与架构，同架构重复上传直接覆盖 amd64 / arm64 槽位"
          />
          <span
            className={cn(
              'rounded-full border px-2.5 py-1 text-[11px]',
              latest
                ? 'border-emerald-500/25 bg-emerald-500/10 text-[var(--ns-success)]'
                : 'border-[var(--ns-border)] text-[var(--ns-text-muted)]'
            )}
          >
            {hostedSlots > 0 ? `已托管 ${hostedSlots} / 2 个槽位` : '尚未托管'}
          </span>
        </div>

        <div className="space-y-3 p-4">
          <div className="space-y-1.5">
            {archTabs.map(item => (
              <SlotRow
                key={item.id}
                label={item.short}
                active={item.id === arch}
                binary={latestFor(item.id)}
                onSelect={() => selectArch(item.id)}
                onCopy={value => void copySHA(value)}
                onDelete={value => setDeletingBinary(value)}
              />
            ))}
          </div>

          <div className="grid gap-3 lg:grid-cols-[minmax(0,1fr)_160px_auto] lg:items-end">
            <div>
              <div className="mb-1 text-[11px] text-[var(--ns-text-muted)]">二进制文件</div>
              <div className="flex min-h-11 items-center gap-3 rounded-lg border border-dashed border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-3 py-2">
                <span className="grid h-8 w-8 shrink-0 place-items-center rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] text-[var(--ns-accent-strong)]">
                  <FileUp className="h-4 w-4" aria-hidden="true" />
                </span>
                <div className="min-w-0 flex-1">
                  <div
                    className={cn(
                      'truncate text-sm',
                      file ? 'text-[var(--ns-text)]' : 'text-[var(--ns-text-muted)]'
                    )}
                  >
                    {file ? file.name : '尚未选择二进制文件'}
                  </div>
                  <div className="mt-0.5 text-[11px] text-[var(--ns-text-muted)]">
                    {file
                      ? `${formatBytes(file.size)} · 待上传`
                      : '支持 ELF 格式 · nacos-nginx-agent'}
                  </div>
                </div>
                {file ? (
                  <button
                    type="button"
                    aria-label="移除已选文件"
                    onClick={clearFile}
                    className="grid h-6 w-6 shrink-0 place-items-center rounded-md text-[var(--ns-text-muted)] transition-colors hover:bg-[var(--ns-hover)] hover:text-[var(--ns-text)]"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                ) : null}
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="ns-btn-md shrink-0"
                  onClick={pickFile}
                >
                  选择文件
                </Button>
              </div>
              <input
                ref={fileInput}
                type="file"
                className="hidden"
                onChange={event => setFile(event.target.files?.[0] ?? null)}
              />
            </div>
            <label className="block">
              <span className="mb-1 block text-[11px] text-[var(--ns-text-muted)]">
                版本号（可选）
              </span>
              <Input
                value={version}
                onChange={event => setVersion(event.target.value)}
                placeholder="留空自动识别"
                className="mono ns-control-lg"
              />
            </label>
            <Button
              type="button"
              className="ns-btn-lg"
              disabled={!file || uploadMutation.isPending}
              onClick={() => uploadMutation.mutate()}
            >
              {uploadMutation.isPending ? <Spinner /> : <UploadCloud />}
              {uploadMutation.isPending ? '上传中…' : '上传托管'}
            </Button>
          </div>
        </div>
      </section>

      <section className="overflow-hidden rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)]">
        <div
          className="flex flex-wrap items-start justify-between gap-3 border-b px-4 py-3.5"
          style={{ borderColor: 'var(--ns-border)' }}
        >
          <SectionHeading
            step="02"
            title="推送更新"
            description="按架构推送最新托管版本；无匹配版本或离线的主机会跳过"
          />
          <div className="text-right text-[11px] leading-5 text-[var(--ns-text-muted)]">
            <div className="font-medium text-[var(--ns-text)]">Linux</div>
            <div>
              {agents.data
                ? `登记 ${targetAgents.length} 台 · 在线 ${onlineTargets} 台`
                : '目标统计加载中'}
            </div>
          </div>
        </div>

        <div className="space-y-3 p-4">
          <div className="grid gap-2 sm:grid-cols-2">
            <PushModeCard
              active={all}
              title="全部主机"
              description={`向 linux/${arch} 全部已登记主机下发`}
              onSelect={() => setAll(true)}
            />
            <PushModeCard
              active={!all}
              title="指定 IP"
              description="按单个 IP、CIDR 网段或 IP 范围筛选"
              onSelect={() => setAll(false)}
            />
          </div>

          {!all ? (
            <div className="rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] p-3">
              <textarea
                value={ips}
                onChange={event => setIps(event.target.value)}
                rows={4}
                placeholder={
                  '输入目标主机 IP（必填），逗号、分号或换行分隔，例如：\n192.0.2.10\n192.0.2.0/24\n192.0.2.1-20\n192.0.2.1-192.0.2.20'
                }
                className="ns-control ns-ip-textarea mono w-full resize-y p-2.5 leading-6"
              />
              <p className="mt-1.5 text-[11px] leading-5 text-[var(--ns-text-muted)]">
                支持：单个 IP、多个 IP、IP 段（a.b.c.d/24）、IP 范围（a.b.c.1-20 或
                a.b.c.1-a.b.c.20）
              </p>
            </div>
          ) : null}

          {!latest ? (
            <div className="flex items-center gap-2 rounded-lg border border-amber-400/30 bg-amber-500/10 px-3 py-2 text-[11px] text-[var(--ns-warning)]">
              <AlertTriangle className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
              该架构尚未上传二进制，上传后才能推送
            </div>
          ) : noTargets ? (
            <div className="flex items-center gap-2 rounded-lg border border-amber-400/30 bg-amber-500/10 px-3 py-2 text-[11px] text-[var(--ns-warning)]">
              <AlertTriangle className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
              该架构暂无已登记 Agent，接入后再推送
            </div>
          ) : null}

          <div
            className="flex flex-wrap items-center justify-between gap-3 border-t pt-3"
            style={{ borderColor: 'var(--ns-border)' }}
          >
            <p className="text-[11px] leading-5 text-[var(--ns-text-muted)]">
              离线主机不会收到推送，上线后会在一轮自动更新检查内补齐
            </p>
            <Button
              type="button"
              variant="success"
              className="h-10 px-5"
              disabled={!latest || noTargets || pushMutation.isPending}
              onClick={push}
            >
              {pushMutation.isPending ? <Spinner /> : <Rocket />}
              {pushMutation.isPending ? '推送中…' : '推送更新'}
            </Button>
          </div>

          {pushResult ? (
            <div className="space-y-3 border-t pt-3" style={{ borderColor: 'var(--ns-border)' }}>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-medium text-[var(--ns-text)]">推送结果</span>
                  <span className="text-[11px] text-[var(--ns-text-muted)]">
                    共 {pushResult.total} 台
                  </span>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <PushPollBadge outcome={pushOutcome} poll={poll} />
                  <span
                    className={`inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] ${pushToneClass[reportedTone]}`}
                  >
                    已上报 {reportedCount} / {pushResult.results.length}
                  </span>
                  {skippedCount > 0 ? (
                    <span className="inline-flex items-center rounded-full border border-[var(--ns-border)] px-2 py-0.5 text-[11px] text-[var(--ns-text-muted)]">
                      已跳过 {skippedCount}
                    </span>
                  ) : null}
                </div>
              </div>
              <div className="overflow-hidden rounded-lg border border-[var(--ns-border)]">
                <div className="bg-[var(--ns-table-head-bg)] pr-2.5">
                  <table className="ns-data-table w-full table-fixed text-center text-sm text-[var(--ns-text-muted)]">
                    <colgroup>
                      <col className="w-[15%]" />
                      <col className="w-[13%]" />
                      <col className="w-[12%]" />
                      <col className="w-[12%]" />
                      <col className="w-[10%]" />
                      <col className="w-[12%]" />
                      <col className="w-[26%]" />
                    </colgroup>
                    <thead>
                      <tr>
                        <th className="px-3 py-2">主机</th>
                        <th className="px-3 py-2">IP</th>
                        <th className="px-3 py-2">当前版本</th>
                        <th className="px-3 py-2">目标版本</th>
                        <th className="px-3 py-2">架构</th>
                        <th className="px-3 py-2">结果</th>
                        <th className="px-3 py-2">说明</th>
                      </tr>
                    </thead>
                  </table>
                </div>
                <div className="ns-scroll-visible max-h-64 overflow-y-auto [scrollbar-gutter:stable]">
                  <table className="ns-data-table w-full table-fixed text-center text-sm">
                    <colgroup>
                      <col className="w-[15%]" />
                      <col className="w-[13%]" />
                      <col className="w-[12%]" />
                      <col className="w-[12%]" />
                      <col className="w-[10%]" />
                      <col className="w-[12%]" />
                      <col className="w-[26%]" />
                    </colgroup>
                    <tbody className="divide-y divide-[var(--ns-border)]">
                      {pushRows.map(item => {
                        const display = pushRowDisplay(item, pushOutcome);
                        return (
                          <tr key={item.agentId} className="ns-table-row-hover">
                            <td className="px-3 py-2 text-xs text-[var(--ns-text)]">
                              {item.hostname || `#${item.agentId}`}
                            </td>
                            <td className="mono px-3 py-2 text-xs text-[var(--ns-text-muted)]">
                              {item.ip || '-'}
                            </td>
                            <td className="px-3 py-2 text-xs text-[var(--ns-text)]">
                              {item.latestVersion || '-'}
                            </td>
                            <td className="px-3 py-2 text-xs text-[var(--ns-text)]">
                              {item.targetVersion || '-'}
                            </td>
                            <td className="mono px-3 py-2 text-xs text-[var(--ns-text-muted)]">
                              {item.arch || '-'}
                            </td>
                            <td className="px-3 py-2">
                              <span
                                className={`inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-[11px] ${pushToneClass[display.tone]}`}
                              >
                                <span className="h-1.5 w-1.5 rounded-full bg-current" />
                                {display.label}
                              </span>
                            </td>
                            <td className="px-3 py-2">
                              <AppTooltip
                                label={display.description}
                                wrap
                                wrapAlign="center"
                                alignText="center"
                                maxWidth={420}
                                maxHeight={200}
                                className="block"
                              >
                                <span className="mx-auto block max-w-80 truncate text-xs text-[var(--ns-text)]">
                                  {display.description}
                                </span>
                              </AppTooltip>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </div>
            </div>
          ) : null}
        </div>
      </section>

      <div className="flex items-start gap-2.5 rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-3.5 py-3 text-[11px] leading-5 text-[var(--ns-text-muted)]">
        <Info
          className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--ns-accent-strong)]"
          aria-hidden="true"
        />
        <div className="space-y-1">
          <p>
            推送后 Agent 自行下载并校验 SHA-256，替换二进制（同目录保留{' '}
            <code className="mono rounded bg-[var(--ns-control-bg)] px-1 py-0.5 text-[10px] text-[var(--ns-text)]">
              .bak
            </code>
            ）后自动重启。自动更新仅接受比当前更高的版本；手动推送不做版本比较，会直接替换为所选版本。新主机首次需手动部署
            Agent，之后才可接收手动推送或自动更新。
          </p>
          <p>
            下载地址{' '}
            <code className="mono rounded bg-[var(--ns-control-bg)] px-1 py-0.5 text-[10px] text-[var(--ns-text)]">
              /api/agent/download?platform=&arch=&version=
            </code>
            ，需携带{' '}
            <code className="mono rounded bg-[var(--ns-control-bg)] px-1 py-0.5 text-[10px] text-[var(--ns-text)]">
              X-Agent-Token
            </code>
            。
          </p>
        </div>
      </div>

      <ConfirmDialog
        open={deletingBinary !== null}
        title="删除托管二进制"
        description="删除后该架构槽位将恢复为未上传状态"
        detail={
          deletingBinary
            ? `确认删除 linux/${deletingBinary.arch} v${deletingBinary.version} 的托管二进制吗？`
            : undefined
        }
        busy={deleteBinaryMutation.isPending}
        onOpenChange={open => !open && setDeletingBinary(null)}
        onConfirm={() => deletingBinary && deleteBinaryMutation.mutate(deletingBinary.id)}
      />
    </div>
  );
}

function SectionHeading({
  step,
  title,
  description,
}: {
  step: string;
  title: string;
  description: string;
}) {
  return (
    <div className="flex items-start gap-3">
      <span className="mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-md border border-blue-400/30 bg-blue-500/10 font-mono text-[11px] text-[var(--ns-accent-strong)]">
        {step}
      </span>
      <div>
        <h3 className="text-sm font-semibold text-[var(--ns-text)]">{title}</h3>
        <p className="mt-0.5 text-[11px] leading-5 text-[var(--ns-text-muted)]">{description}</p>
      </div>
    </div>
  );
}

function SlotRow({
  label,
  active,
  binary,
  onSelect,
  onCopy,
  onDelete,
}: {
  label: string;
  active: boolean;
  binary?: AgentBinary;
  onSelect: () => void;
  onCopy: (value: string) => void;
  onDelete: (binary: AgentBinary) => void;
}) {
  return (
    <div
      className={cn(
        'flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-lg border px-3 py-2 text-[11px]',
        active
          ? 'border-[rgba(59,130,246,0.4)] bg-[var(--ns-accent-soft)]'
          : 'border-[var(--ns-border)] bg-[var(--ns-control-bg)]'
      )}
    >
      <button
        type="button"
        onClick={onSelect}
        className="w-20 shrink-0 text-left font-mono text-[var(--ns-text)]"
      >
        {label}
      </button>
      {binary ? (
        <>
          <span className="rounded-full border border-emerald-500/25 bg-emerald-500/10 px-2 py-0.5 text-[var(--ns-success)]">
            v{binary.version}
          </span>
          <span className="mono text-[var(--ns-text-muted)]">{binary.goVersion || '-'}</span>
          <span className="text-[var(--ns-text-muted)]">{formatBytes(binary.size)}</span>
          <span className="text-[var(--ns-text-muted)]">{formatTime(binary.createdAt)}</span>
          <span className="mono min-w-0 flex-1 truncate text-[10px] text-[var(--ns-text-muted)]">
            {binary.sha256}
          </span>
          <button
            type="button"
            onClick={() => onCopy(binary.sha256)}
            className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-md border border-[var(--ns-border)] px-2 py-0.5 text-[10px] text-[var(--ns-text-muted)] transition-colors hover:border-blue-400/40 hover:text-[var(--ns-accent-strong)]"
          >
            <Copy className="h-2.5 w-2.5" />
            复制
          </button>
          <button
            type="button"
            onClick={() => onDelete(binary)}
            className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-md border border-rose-400/30 px-2 py-0.5 text-[10px] text-[var(--ns-danger)] transition-colors hover:border-rose-400/60 hover:bg-rose-500/10"
          >
            <Trash2 className="h-2.5 w-2.5" />
            删除
          </button>
        </>
      ) : (
        <span className="text-[var(--ns-text-muted)]">未上传</span>
      )}
    </div>
  );
}

function PushModeCard({
  active,
  title,
  description,
  onSelect,
}: {
  active: boolean;
  title: string;
  description: string;
  onSelect: () => void;
}) {
  return (
    <label
      className={cn(
        'flex cursor-pointer items-start gap-3 rounded-lg border px-3 py-2.5 transition-colors',
        active
          ? 'border-blue-400/50 bg-blue-500/10'
          : 'border-[var(--ns-border)] bg-[var(--ns-control-bg)] hover:border-blue-400/30'
      )}
    >
      <input
        type="radio"
        name="agent-push-mode"
        className="sr-only"
        checked={active}
        onChange={onSelect}
      />
      <span
        className={cn(
          'mt-0.5 grid h-4 w-4 shrink-0 place-items-center rounded-full border',
          active ? 'border-blue-400' : 'border-[var(--ns-border)]'
        )}
      >
        {active ? <span className="h-1.5 w-1.5 rounded-full bg-blue-400" /> : null}
      </span>
      <span>
        <span className="block text-sm font-medium text-[var(--ns-text)]">{title}</span>
        <span className="mt-0.5 block text-[11px] leading-5 text-[var(--ns-text-muted)]">
          {description}
        </span>
      </span>
    </label>
  );
}
