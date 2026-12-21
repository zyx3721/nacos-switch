import { Fragment, useEffect, useMemo, useRef, useState, type CSSProperties } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Activity, ArrowLeft, RefreshCw } from 'lucide-react';
import {
  monitorStatusLabel,
  monitorTone,
  restoreStatusLabel,
  restoreTone,
  spugRequestTone,
} from '@/lib/spug';
import { parseTerminalLog, type TerminalLogStyle } from '@/lib/terminal-log';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { SpugLogo } from '@/components/SpugLogo';
import { Badge, EmptyState, ErrorBox, Spinner } from '@/components/ui/primitives';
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
import { api, type SpugReleaseLogItem, type SpugReleaseLogs } from '@/lib/api';

export function SpugReleaseLogsDialog({
  open,
  requestId,
  onOpenChange,
  onBack,
  onBackground,
}: {
  open: boolean;
  requestId: number;
  onOpenChange: (open: boolean) => void;
  onBack?: () => void;
  onBackground?: () => void;
}) {
  const [full, setFull] = useState(false);
  const logs = useQuery({
    queryKey: ['spug-release-logs', requestId, full],
    queryFn: () =>
      api.get<SpugReleaseLogs>(`/api/spug/release/${requestId}/logs${full ? '?full=1' : ''}`),
    enabled: open && requestId > 0,
    retry: false,
    refetchInterval: query => {
      if (full) return false;
      const data = query.state.data as SpugReleaseLogs | undefined;
      if (!data || data.statusTerminal) return false;
      return Math.max(1, data.pollIntervalSec || 3) * 1000;
    },
  });

  useEffect(() => {
    setFull(false);
  }, [open, requestId]);

  const outputs = useMemo(() => logs.data?.outputs ?? [], [logs.data]);
  const running = !logs.data?.statusTerminal;
  const handleBack = onBack ?? (() => onOpenChange(false));
  const handleBackground = onBackground ?? (() => onOpenChange(false));
  const backgroundLabel = onBackground ? (running ? '后台继续监控' : '完成') : '关闭';

  return (
    <Dialog
      open={open}
      onOpenChange={next => {
        if (!next) setFull(false);
        onOpenChange(next);
      }}
    >
      <DialogContent className="h-[88vh] max-w-[1000px]">
        <DialogHeader>
          <div className="flex items-center gap-2">
            <SpugLogo size={20} className="text-[var(--ns-accent-strong)]" />
            <DialogTitle>发布日志 #{requestId}</DialogTitle>
            {logs.data ? (
              <AppTooltip
                label={`Spug 发布申请状态：${logs.data.statusLabel}`}
                wrap
                wrapAlign="center"
                alignText="center"
                maxWidth={320}
              >
                <Badge tone={spugRequestTone(logs.data.status)}>{logs.data.statusLabel}</Badge>
              </AppTooltip>
            ) : null}
            {logs.data?.releaseStatus ? (
              <AppTooltip
                label={`发布联动监控状态：${monitorStatusLabel(logs.data.releaseStatus)}`}
                wrap
                wrapAlign="center"
                alignText="center"
                maxWidth={320}
              >
                <Badge tone={monitorTone(logs.data.releaseStatus)}>
                  {monitorStatusLabel(logs.data.releaseStatus)}
                </Badge>
              </AppTooltip>
            ) : null}
            {logs.data?.restoreStatus ? (
              <AppTooltip
                label={`nginx 恢复状态：${restoreStatusLabel(logs.data.restoreStatus, logs.data.releaseStatus)}`}
                wrap
                wrapAlign="center"
                alignText="center"
                maxWidth={320}
              >
                <Badge tone={restoreTone(logs.data.restoreStatus)}>
                  {restoreStatusLabel(logs.data.restoreStatus, logs.data.releaseStatus)}
                </Badge>
              </AppTooltip>
            ) : null}
          </div>
          <DialogDescription>
            {logs.error
              ? logs.data
                ? '日志刷新失败，当前显示上一次读取内容'
                : '读取 Spug 日志失败，请检查 Spug 连接后重试'
              : full
                ? '完整日志模式，已暂停自动刷新'
                : logs.data?.statusTerminal
                  ? '发布已结束，日志停止刷新'
                  : '发布进行中，按环境配置的轮询间隔自动刷新日志'}
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="flex min-h-0 flex-1 flex-col" style={{ overflow: 'hidden' }}>
          {logs.error && !logs.data ? (
            <div className="flex flex-1 flex-col items-start gap-3">
              <ErrorBox message={(logs.error as Error).message} />
              <Button
                variant="outline"
                onClick={() => void logs.refetch()}
                disabled={logs.isFetching}
              >
                <RefreshCw />
                {logs.isFetching ? '重试中' : '重试'}
              </Button>
            </div>
          ) : logs.isLoading ? (
            <div className="flex flex-1 items-center justify-center gap-2 text-sm text-[var(--ns-text-muted)]">
              <Spinner /> 正在读取 Spug 发布日志
            </div>
          ) : (
            <div className="flex min-h-0 flex-1 flex-col gap-3">
              {logs.error ? <ErrorBox message={(logs.error as Error).message} /> : null}
              {!outputs.length ? (
                <EmptyState title="暂无发布日志" description="Spug 尚未产生日志，稍后会自动刷新" />
              ) : (
                <>
                  {logs.data?.truncated ? (
                    <div className="shrink-0 rounded-lg border border-amber-500/25 bg-amber-500/10 px-3 py-2 text-xs text-[var(--ns-warning)]">
                      日志内容较大，已按单主机 512 KB、单次 2 MB 截断
                    </div>
                  ) : null}
                  <div className="ns-scroll-visible flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto overscroll-contain [scrollbar-gutter:stable]">
                    {outputs.map(output => (
                      <LogOutputPanel key={output.key} output={output} />
                    ))}
                  </div>
                </>
              )}
            </div>
          )}
        </DialogBody>
        <DialogFooter className="flex-wrap">
          <span className="mr-auto flex items-center gap-1.5 text-xs text-[var(--ns-text-muted)]">
            <Activity className="h-3.5 w-3.5" />
            关闭后可在顶栏「后台任务」继续查看
          </span>
          {full ? (
            <Button variant="outline" className="ns-btn-blue-soft" onClick={() => setFull(false)}>
              返回实时日志
            </Button>
          ) : logs.data?.truncated ? (
            <Button
              variant="outline"
              className="ns-btn-blue-soft"
              onClick={() => setFull(true)}
              disabled={logs.isFetching}
            >
              加载完整日志
            </Button>
          ) : null}
          {onBack ? (
            <Button variant="outline" onClick={handleBack}>
              <ArrowLeft />
              返回
            </Button>
          ) : null}
          <Button
            variant={onBackground ? (running ? 'warning' : 'primary') : 'outline'}
            onClick={handleBackground}
          >
            {onBackground && running ? <Activity /> : null}
            {backgroundLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function LogOutputPanel({ output }: { output: SpugReleaseLogItem }) {
  const contentRef = useRef<HTMLPreElement>(null);
  const lines = useMemo(() => parseTerminalLog(output.data), [output.data]);
  const hasContent = lines.some(line => line.some(token => token.text.length > 0));
  useEffect(() => {
    const element = contentRef.current;
    if (element) element.scrollTop = element.scrollHeight;
  }, [output.data]);
  return (
    <div className="flex h-[calc(50%_-_0.375rem)] min-h-0 shrink-0 flex-col overflow-hidden rounded-xl border border-[var(--ns-border)]">
      <div className="flex shrink-0 flex-wrap items-center gap-2 border-b border-[var(--ns-border)] bg-[var(--ns-surface-soft)] px-3 py-2 text-xs">
        <span className="font-medium text-[var(--ns-text)]">{output.title || output.key}</span>
        {output.key === 'local' ? <Badge tone="purple">构建</Badge> : null}
        {output.status ? <Badge tone={outputTone(output.status)}>{output.status}</Badge> : null}
        {output.step > 0 ? (
          <AppTooltip
            label="Spug 返回的当前阶段进度，不代表剩余时间"
            placement="top"
            maxWidth={360}
          >
            <span className="cursor-help text-[var(--ns-text-muted)]">进度 {output.step}%</span>
          </AppTooltip>
        ) : null}
        {output.truncated ? (
          <AppTooltip label="日志超过单主机 512 KB，已截断展示" placement="top" maxWidth={320}>
            <span className="cursor-help text-[var(--ns-warning)]">已截断</span>
          </AppTooltip>
        ) : null}
      </div>
      <pre
        ref={contentRef}
        className="ns-scroll-visible min-h-0 flex-1 overflow-y-auto overscroll-contain whitespace-pre-wrap break-words bg-[var(--ns-surface)] px-3 py-2 text-xs leading-5 text-[var(--ns-text)]"
      >
        {hasContent
          ? lines.map((line, lineIndex) => (
              <Fragment key={lineIndex}>
                {line.map((token, tokenIndex) => (
                  <span key={tokenIndex} style={terminalTokenStyle(token.style)}>
                    {token.text}
                  </span>
                ))}
                {lineIndex < lines.length - 1 ? '\n' : null}
              </Fragment>
            ))
          : '暂无日志'}
      </pre>
    </div>
  );
}

function terminalTokenStyle(style: TerminalLogStyle): CSSProperties | undefined {
  const result: CSSProperties = {};
  if (style.color) result.color = style.color;
  if (style.bold) result.fontWeight = 600;
  if (style.dim) result.opacity = 0.72;
  if (style.italic) result.fontStyle = 'italic';
  if (style.underline) result.textDecoration = 'underline';
  return Object.keys(result).length ? result : undefined;
}

function outputTone(status: string): 'green' | 'red' | 'yellow' | 'blue' | 'slate' {
  if (status === 'success') return 'green';
  if (status === 'failed') return 'red';
  if (status === 'running') return 'blue';
  return 'slate';
}
