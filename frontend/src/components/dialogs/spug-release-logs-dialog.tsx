import { useEffect, useMemo, useRef } from 'react';
import { useQuery } from '@tanstack/react-query';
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
import { api, type SpugReleaseLogs } from '@/lib/api';

export function SpugReleaseLogsDialog({
  open,
  requestId,
  onOpenChange,
}: {
  open: boolean;
  requestId: number;
  onOpenChange: (open: boolean) => void;
}) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const logs = useQuery({
    queryKey: ['spug-release-logs', requestId],
    queryFn: () => api.get<SpugReleaseLogs>(`/api/spug/release/${requestId}/logs`),
    enabled: open && requestId > 0,
    retry: false,
    refetchInterval: query => {
      const data = query.state.data as SpugReleaseLogs | undefined;
      if (!data || data.statusTerminal) return false;
      return Math.max(1, data.pollIntervalSec || 3) * 1000;
    },
  });

  const outputs = useMemo(() => logs.data?.outputs ?? [], [logs.data]);

  useEffect(() => {
    if (!open) return;
    const container = scrollRef.current;
    if (container) container.scrollTop = container.scrollHeight;
  }, [open, logs.data?.updatedAt]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[1000px]">
        <DialogHeader>
          <div className="flex items-center gap-2">
            <SpugLogo size={20} className="text-[var(--ns-accent-strong)]" />
            <DialogTitle>发布日志 #{requestId}</DialogTitle>
            {logs.data ? (
              <Badge tone={releaseTone(logs.data.status)}>{logs.data.statusLabel}</Badge>
            ) : null}
            {logs.data?.releaseStatus ? (
              <Badge tone={monitorTone(logs.data.releaseStatus)}>
                {releaseStatusLabel(logs.data.releaseStatus)}
              </Badge>
            ) : null}
          </div>
          <DialogDescription>
            {logs.data?.statusTerminal
              ? '发布已结束，日志停止刷新'
              : '发布进行中，按环境配置的轮询间隔自动刷新日志'}
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="min-h-[320px]">
          {logs.error ? (
            <ErrorBox message={(logs.error as Error).message} />
          ) : logs.isLoading ? (
            <div className="flex min-h-[260px] items-center justify-center gap-2 text-sm text-[var(--ns-text-muted)]">
              <Spinner /> 正在读取 Spug 发布日志
            </div>
          ) : !outputs.length ? (
            <EmptyState title="暂无发布日志" description="Spug 尚未产生日志，稍后会自动刷新" />
          ) : (
            <div
              ref={scrollRef}
              className="ns-select-scrollbar max-h-[60vh] space-y-3 overflow-y-auto overscroll-contain pr-2"
            >
              {logs.data?.truncated ? (
                <div className="rounded-lg border border-amber-500/25 bg-amber-500/10 px-3 py-2 text-xs text-[var(--ns-warning)]">
                  日志内容较大，已按单主机 256 KB、单次 1 MB 截断
                </div>
              ) : null}
              {outputs.map(output => (
                <div
                  key={output.key}
                  className="overflow-hidden rounded-xl border border-[var(--ns-border)]"
                >
                  <div className="flex flex-wrap items-center gap-2 border-b border-[var(--ns-border)] bg-[var(--ns-surface-soft)] px-3 py-2 text-xs">
                    <span className="font-medium text-[var(--ns-text)]">
                      {output.title || output.key}
                    </span>
                    {output.key === 'local' ? <Badge tone="purple">构建</Badge> : null}
                    {output.status ? (
                      <Badge tone={outputTone(output.status)}>{output.status}</Badge>
                    ) : null}
                    {output.step > 0 ? (
                      <span className="text-[var(--ns-text-muted)]">进度 {output.step}%</span>
                    ) : null}
                    {output.truncated ? (
                      <span className="text-[var(--ns-warning)]">已截断</span>
                    ) : null}
                  </div>
                  <pre className="max-h-64 overflow-auto whitespace-pre-wrap break-words bg-[var(--ns-surface)] px-3 py-2 text-xs leading-5 text-[var(--ns-text)]">
                    {output.data || '暂无日志'}
                  </pre>
                </div>
              ))}
            </div>
          )}
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            关闭
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function releaseStatusLabel(status: string): string {
  switch (status) {
    case 'monitoring':
      return '发布监控中';
    case 'success':
      return '发布成功';
    case 'failed':
      return '发布失败';
    case 'unknown':
      return '结果未知';
    default:
      return status;
  }
}

function monitorTone(status: string): 'green' | 'red' | 'yellow' | 'blue' | 'slate' {
  if (status === 'success') return 'green';
  if (status === 'failed') return 'red';
  if (status === 'unknown') return 'yellow';
  if (status === 'monitoring') return 'blue';
  return 'slate';
}

function outputTone(status: string): 'green' | 'red' | 'yellow' | 'blue' | 'slate' {
  if (status === 'success') return 'green';
  if (status === 'failed') return 'red';
  if (status === 'running') return 'blue';
  return 'slate';
}

function releaseTone(status: string): 'green' | 'red' | 'yellow' | 'blue' | 'slate' {
  if (status === '3' || status === '4') return 'green';
  if (status === '-3' || status === '-1') return 'red';
  if (status === '2') return 'blue';
  if (status === '0' || status === '1') return 'yellow';
  return 'slate';
}
