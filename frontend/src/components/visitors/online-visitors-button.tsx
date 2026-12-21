import { useEffect, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useRouterState } from '@tanstack/react-router';
import { Globe2, RefreshCw, Users } from 'lucide-react';
import { api, type VisitorEntry, type VisitorsResponse } from '@/lib/api';
import { cn } from '@/lib/utils';
import { visitorPathLabel, visitorRelativeTime, visitorUserAgentLabel } from '@/lib/visitor';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { Badge, EmptyState, Spinner } from '@/components/ui/primitives';

const keepaliveIntervalMs = 20000;
const activePollMs = 4000;
const idlePollMs = 20000;
const interactionThrottleMs = 5000;
const interactionEvents = ['pointerdown', 'keydown', 'wheel', 'scroll'] as const;
const interactionListenerOptions = { passive: true, capture: true } as const;

function postVisitorHeartbeat(pathname: string, active: boolean) {
  void api
    .post('/api/visitors/heartbeat', { path: pathname, active })
    .catch(() => undefined);
}

export function OnlineVisitorsButton() {
  const [open, setOpen] = useState(false);
  const [clock, setClock] = useState(() => Date.now());
  const rootRef = useRef<HTMLDivElement | null>(null);
  const pathname = useRouterState({ select: state => state.location.pathname });
  const pathnameRef = useRef(pathname);
  const lastInteractionRef = useRef(0);

  useEffect(() => {
    pathnameRef.current = pathname;
    lastInteractionRef.current = Date.now();
    postVisitorHeartbeat(pathname, true);
  }, [pathname]);

  useEffect(() => {
    const sendInteraction = () => {
      const now = Date.now();
      if (now - lastInteractionRef.current < interactionThrottleMs) return;
      lastInteractionRef.current = now;
      postVisitorHeartbeat(pathnameRef.current, true);
    };
    interactionEvents.forEach(eventName => {
      document.addEventListener(eventName, sendInteraction, interactionListenerOptions);
    });
    return () => {
      interactionEvents.forEach(eventName => {
        document.removeEventListener(eventName, sendInteraction, { capture: true });
      });
    };
  }, []);

  useEffect(() => {
    let timer: number | null = null;
    const stop = () => {
      if (timer === null) return;
      window.clearInterval(timer);
      timer = null;
    };
    const start = () => {
      stop();
      timer = window.setInterval(
        () => postVisitorHeartbeat(pathnameRef.current, false),
        keepaliveIntervalMs
      );
    };
    const onVisibilityChange = () => {
      if (document.visibilityState !== 'visible') {
        stop();
        return;
      }
      postVisitorHeartbeat(pathnameRef.current, false);
      start();
    };
    if (document.visibilityState === 'visible') start();
    document.addEventListener('visibilitychange', onVisibilityChange);
    return () => {
      stop();
      document.removeEventListener('visibilitychange', onVisibilityChange);
    };
  }, []);

  const visitorsQuery = useQuery({
    queryKey: ['online-visitors'],
    queryFn: () => api.get<VisitorsResponse>('/api/visitors'),
    refetchInterval: open ? activePollMs : idlePollMs,
    refetchIntervalInBackground: true,
  });

  useEffect(() => {
    if (!open) return;
    setClock(Date.now());
    const timer = window.setInterval(() => setClock(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false);
    };
    document.addEventListener('pointerdown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('pointerdown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  const visitors = visitorsQuery.data?.items ?? [];
  const onlineCount = visitors.length;
  const selfIp = visitorsQuery.data?.selfIp ?? '';
  const windowSeconds = visitorsQuery.data?.onlineWindowSec ?? 60;
  const now = Math.max(clock, visitorsQuery.dataUpdatedAt || 0);

  return (
    <div ref={rootRef} className="relative">
      <AppTooltip label="在线访客" placement="bottom">
        <button
          type="button"
          onClick={() => setOpen(value => !value)}
          className={cn('ns-btn ns-btn-outline ns-btn-icon relative', open && 'ns-btn-active')}
          aria-label="在线访客"
          aria-expanded={open}
        >
          <Users />
          {onlineCount > 0 ? (
            <span
              key={onlineCount}
              className="ns-task-count"
              aria-live="polite"
              aria-label={`${onlineCount} 位在线访客`}
            >
              {onlineCount > 9 ? '9+' : onlineCount}
            </span>
          ) : null}
        </button>
      </AppTooltip>

      {open ? (
        <div className="ns-task-popover" role="dialog" aria-label="在线访客">
          <div
            className="flex items-center justify-between gap-3 border-b px-4 py-3"
            style={{ borderColor: 'var(--ns-border)' }}
          >
            <div>
              <p className="flex items-center gap-2 text-sm font-semibold text-[var(--ns-text)]">
                <Users className="h-4 w-4 text-[var(--ns-accent)]" />
                在线访客
              </p>
              <p className="mt-0.5 text-[11px] text-[var(--ns-text-muted)]">
                最近 {windowSeconds} 秒内在线 · 时间显示最近操作
              </p>
            </div>
            <Badge tone={onlineCount > 0 ? 'blue' : 'slate'} dot>
              {onlineCount > 0 ? `${onlineCount} 人在线` : '暂无访客'}
            </Badge>
          </div>

          <div className="ns-scroll-visible min-h-0 flex-1 overflow-y-auto p-3">
            {visitorsQuery.isLoading ? (
              <div className="flex items-center justify-center gap-2 py-12 text-sm text-[var(--ns-text-muted)]">
                <Spinner /> 加载在线访客
              </div>
            ) : visitorsQuery.error ? (
              <div className="flex flex-col items-center gap-3 py-10">
                <p className="text-sm text-[var(--ns-danger)]">在线访客加载失败</p>
                <button
                  type="button"
                  onClick={() => void visitorsQuery.refetch()}
                  className="ns-btn ns-btn-outline ns-btn-sm"
                >
                  <RefreshCw /> 重新加载
                </button>
              </div>
            ) : visitors.length === 0 ? (
              <EmptyState
                title="暂无在线访客"
                description="有人打开控制台后，会在这里实时显示访问 IP"
              />
            ) : (
              <div className="space-y-2">
                {visitors.map(visitor => (
                  <VisitorRow
                    key={visitor.ip}
                    visitor={visitor}
                    self={Boolean(selfIp) && visitor.ip === selfIp}
                    now={now}
                  />
                ))}
              </div>
            )}
          </div>

          <div
            className="border-t px-4 py-2.5 text-[11px] text-[var(--ns-text-muted)]"
            style={{ borderColor: 'var(--ns-border)' }}
          >
            每 {Math.round(activePollMs / 1000)} 秒自动刷新 · 离开后约 {windowSeconds} 秒自动移除
          </div>
        </div>
      ) : null}
    </div>
  );
}

function VisitorRow({
  visitor,
  self,
  now,
}: {
  visitor: VisitorEntry;
  self: boolean;
  now: number;
}) {
  const pathLabel = visitorPathLabel(visitor.lastPath);
  const agentLabel = visitorUserAgentLabel(visitor.userAgent);
  return (
    <div
      className={cn(
        'ns-visitor-row group flex items-start gap-3 rounded-xl border px-3 py-2.5 transition duration-200 ease-out hover:-translate-y-0.5 hover:border-[var(--ns-accent)] hover:bg-[var(--ns-accent-soft)] hover:shadow-[0_10px_22px_rgba(37,99,235,0.14)] motion-reduce:transform-none motion-reduce:transition-none',
        self
          ? 'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)]'
          : 'border-transparent bg-[var(--ns-control-bg)]'
      )}
    >
      <span className="ns-visitor-avatar relative mt-0.5 grid h-8 w-8 shrink-0 place-items-center rounded-lg">
        <Globe2 className="h-4 w-4" />
        <span className="absolute -right-0.5 -top-0.5 h-2 w-2 rounded-full bg-emerald-500 ring-2 ring-[var(--ns-popover-bg)] transition-transform duration-200 group-hover:scale-125" />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 items-center gap-1.5">
          <span className="mono truncate text-[13px] font-semibold text-[var(--ns-text)]">
            {visitor.ip}
          </span>
          {self ? (
            <span className="ns-visitor-self-badge shrink-0 rounded-full px-1.5 py-0.5 text-[10px] font-semibold leading-none">
              我
            </span>
          ) : null}
        </div>
        <AppTooltip
          label={visitor.userAgent || '未上报 User-Agent'}
          wrap
          wrapAlign="center"
          maxWidth={420}
          className="mt-0.5 block w-fit max-w-full"
        >
          <p className="cursor-help truncate text-[11px] text-[var(--ns-text-muted)]">
            {pathLabel} · {agentLabel}
          </p>
        </AppTooltip>
      </div>
      <AppTooltip
        label="最近操作时间，页面可见时由保活心跳维持在线"
        className="shrink-0 cursor-help pt-0.5"
      >
        <span className="whitespace-nowrap text-[11px] text-[var(--ns-text-muted)] transition-colors duration-200 group-hover:text-[var(--ns-text)]">
          {visitorRelativeTime(visitor.lastActive || visitor.lastSeen, now)}
        </span>
      </AppTooltip>
    </div>
  );
}
