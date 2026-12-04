import { useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';
import { api, type Agent, type AgentTask } from '@/lib/api';
import { cn } from '@/lib/utils';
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

type UpdatePhase = 'running' | 'success' | 'failed';
type LogTone = 'info' | 'success' | 'error';

type UpdateLog = {
  id: number;
  time: string;
  text: string;
  tone: LogTone;
};

const logToneClass: Record<LogTone, string> = {
  info: 'text-[var(--ns-text)]',
  success: 'text-[var(--ns-success)]',
  error: 'text-[var(--ns-danger)]',
};

const phaseText: Record<UpdatePhase, string> = {
  running: '正在更新',
  success: '更新完成',
  failed: '更新失败',
};

const phaseClass: Record<UpdatePhase, string> = {
  running: 'text-[var(--ns-accent-strong)]',
  success: 'text-[var(--ns-success)]',
  failed: 'text-[var(--ns-danger)]',
};

function nowText() {
  return new Date().toLocaleTimeString('zh-CN', { hour12: false });
}

function taskMessage(task: AgentTask) {
  if (!task.result) return '';
  try {
    const parsed = JSON.parse(task.result) as { message?: unknown };
    return typeof parsed.message === 'string' ? parsed.message : '';
  } catch {
    return '';
  }
}

export function AgentUpdateDialog({
  open,
  agent,
  onOpenChange,
  onFinished,
}: {
  open: boolean;
  agent: Agent | null;
  onOpenChange: (open: boolean) => void;
  onFinished?: () => void;
}) {
  const [phase, setPhase] = useState<UpdatePhase>('running');
  const [progress, setProgress] = useState(6);
  const [logs, setLogs] = useState<UpdateLog[]>([]);
  const [currentVersion, setCurrentVersion] = useState('');
  const [targetVersion, setTargetVersion] = useState('');
  const [elapsed, setElapsed] = useState(0);
  const [runId, setRunId] = useState(0);

  const agentRef = useRef<Agent | null>(agent);
  agentRef.current = agent;
  const onFinishedRef = useRef(onFinished);
  onFinishedRef.current = onFinished;
  const activeRef = useRef(false);
  const logIdRef = useRef(0);
  const startedRef = useRef(0);
  const progressCapRef = useRef(38);
  const progressTimerRef = useRef<number | null>(null);
  const pollTimerRef = useRef<number | null>(null);
  const timeoutTimerRef = useRef<number | null>(null);
  const logBoxRef = useRef<HTMLDivElement | null>(null);
  const baselineRef = useRef({ version: '', lastSeenAt: '' });
  const seenTaskRef = useRef<number | null>(null);
  const finishedRef = useRef(false);
  const agentId = agent?.id ?? null;

  useEffect(() => {
    if (!open || agentId === null) return;
    const target = agentRef.current;
    if (!target) return;

    activeRef.current = true;
    finishedRef.current = false;
    startedRef.current = Date.now();
    progressCapRef.current = 38;
    baselineRef.current = { version: target.version, lastSeenAt: target.lastSeenAt };
    seenTaskRef.current = null;
    logIdRef.current = 0;
    setPhase('running');
    setProgress(6);
    setLogs([]);
    setElapsed(0);
    setCurrentVersion(target.version);
    setTargetVersion(target.latestVersion || '');

    const pushLog = (text: string, tone: LogTone = 'info') => {
      logIdRef.current += 1;
      const entry: UpdateLog = { id: logIdRef.current, time: nowText(), text, tone };
      setLogs(previous => [...previous, entry]);
    };

    const clearTimers = () => {
      if (pollTimerRef.current !== null) {
        window.clearTimeout(pollTimerRef.current);
        pollTimerRef.current = null;
      }
      if (timeoutTimerRef.current !== null) {
        window.clearTimeout(timeoutTimerRef.current);
        timeoutTimerRef.current = null;
      }
    };

    const finish = (next: UpdatePhase, text: string, tone: LogTone) => {
      if (!activeRef.current || finishedRef.current) return;
      finishedRef.current = true;
      clearTimers();
      if (progressTimerRef.current !== null) {
        window.clearInterval(progressTimerRef.current);
        progressTimerRef.current = null;
      }
      pushLog(text, tone);
      setPhase(next);
      setProgress(current => (next === 'success' ? 100 : current));
      if (next === 'success') {
        toast.success(`${target.hostname || `#${target.id}`} 已更新至 v${target.latestVersion}`);
      } else {
        toast.error(`${target.hostname || `#${target.id}`} 更新失败：${text}`);
      }
      onFinishedRef.current?.();
    };

    pushLog(`开始向 ${target.hostname || `#${target.id}`} 下发更新任务`);

    progressTimerRef.current = window.setInterval(() => {
      setElapsed(Math.floor((Date.now() - startedRef.current) / 1000));
      setProgress(current => Math.min(progressCapRef.current, current + 1));
    }, 450);

    const poll = async () => {
      if (!activeRef.current || finishedRef.current) return;
      try {
        const detail = await api.get<{ agent: Agent; tasks: AgentTask[] }>(
          `/api/agents/${target.id}`
        );
        if (!activeRef.current || finishedRef.current) return;
        setCurrentVersion(detail.agent.version);
        const task = detail.tasks.find(item => item.type === 'update');
        if (task && seenTaskRef.current !== task.id) {
          seenTaskRef.current = task.id;
          if (task.status === 'failed') {
            finish('failed', task.error || 'Agent 执行更新任务失败', 'error');
            return;
          }
          if (task.status === 'success') {
            const message = taskMessage(task);
            progressCapRef.current = 88;
            setProgress(current => Math.max(current, 70));
            pushLog(message ? `Agent 回执：${message}` : 'Agent 已替换二进制，准备重启', 'success');
          }
        }
        const targetVersionValue = target.latestVersion || '';
        const sameVersion = baselineRef.current.version === targetVersionValue;
        const restarted =
          detail.agent.version === targetVersionValue &&
          (!sameVersion || detail.agent.lastSeenAt !== baselineRef.current.lastSeenAt);
        if (restarted) {
          finish('success', `Agent 已重启并上报 v${detail.agent.version}`, 'success');
          return;
        }
        pushLog(`等待 Agent 重启上报，当前版本 ${detail.agent.version || '未知'}`, 'info');
        pollTimerRef.current = window.setTimeout(() => void poll(), 2500);
      } catch (error) {
        if (!activeRef.current || finishedRef.current) return;
        finish('failed', (error as Error).message, 'error');
      }
    };

    const run = async () => {
      try {
        await api.post<{ message: string }>(`/api/agents/${target.id}/update`);
        if (!activeRef.current || finishedRef.current) return;
        progressCapRef.current = 68;
        setProgress(current => Math.max(current, 52));
        pushLog('更新任务已下发，Agent 正在校验并替换二进制', 'info');
        pollTimerRef.current = window.setTimeout(() => void poll(), 1200);
      } catch (error) {
        if (!activeRef.current || finishedRef.current) return;
        finish('failed', (error as Error).message, 'error');
      }
    };

    void run();

    timeoutTimerRef.current = window.setTimeout(() => {
      if (!activeRef.current || finishedRef.current) return;
      finish('failed', '等待 Agent 重启超时，请检查 Agent 日志', 'error');
    }, 90000);

    return () => {
      activeRef.current = false;
      finishedRef.current = true;
      clearTimers();
      if (progressTimerRef.current !== null) {
        window.clearInterval(progressTimerRef.current);
        progressTimerRef.current = null;
      }
    };
  }, [open, agentId, runId]);

  useEffect(() => {
    const element = logBoxRef.current;
    if (!element) return;
    const nearBottom = element.scrollHeight - element.scrollTop - element.clientHeight < 40;
    if (nearBottom) element.scrollTop = element.scrollHeight;
  }, [logs]);

  const hostname = agent?.hostname || (agent ? `#${agent.id}` : '');

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[88vh]">
        <DialogHeader>
          <DialogTitle>Agent 更新 · {hostname}</DialogTitle>
          <DialogDescription>
            {agent?.ip || '-'} · 当前 {currentVersion || '-'} → 目标 {targetVersion || '-'}
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="ns-scroll-visible space-y-4">
          <div>
            <div className="flex items-center justify-between text-xs">
              <span className={cn('font-medium', phaseClass[phase])}>{phaseText[phase]}</span>
              <span className="mono text-[var(--ns-text-muted)]">{progress}%</span>
            </div>
            <div className="mt-2 h-2 overflow-hidden rounded-full bg-slate-800">
              <div
                className={cn(
                  'h-full rounded-full transition-all duration-500',
                  phase === 'failed'
                    ? 'bg-rose-500/60'
                    : phase === 'success'
                      ? 'bg-emerald-500/60'
                      : 'bg-blue-500/60'
                )}
                style={{ width: `${progress}%` }}
              />
            </div>
          </div>

          <div>
            <div className="mb-2 flex items-center justify-between">
              <span className="text-xs font-medium text-[var(--ns-text)]">更新日志</span>
              <span className="text-[11px] text-[var(--ns-text-muted)]">已用时 {elapsed} 秒</span>
            </div>
            <div
              ref={logBoxRef}
              className="ns-scroll-visible h-48 overflow-auto rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] p-3 font-mono text-[11px] leading-5"
            >
              {logs.map(log => (
                <div key={log.id} className="flex gap-2">
                  <span className="shrink-0 text-[var(--ns-text-muted)]">{log.time}</span>
                  <span className={logToneClass[log.tone]}>{log.text}</span>
                </div>
              ))}
            </div>
          </div>

          <p className="rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-3 py-2 text-[11px] leading-5 text-[var(--ns-text-muted)]">
            Agent 会自行下载新二进制并校验 SHA-256，替换后自动重启；重启期间连接短暂中断属于正常现象
          </p>
        </DialogBody>
        <DialogFooter>
          {phase === 'failed' ? (
            <Button variant="outline" onClick={() => setRunId(value => value + 1)}>
              重新更新
            </Button>
          ) : null}
          <Button onClick={() => onOpenChange(false)}>关闭</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
