import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { KeyRound, RefreshCw, Server, type LucideIcon } from 'lucide-react';
import { cn } from '@/lib/utils';
import { Card, PageHeader } from '@/components/ui/primitives';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { AgentListPanel } from '@/components/agents/agent-list-panel';
import { AgentTokenPanel } from '@/components/agents/agent-token-panel';
import { AgentUpdatePanel } from '@/components/agents/agent-update-panel';

type AgentTab = 'list' | 'tokens' | 'update';

type Indicator = { x: number; y: number; width: number; height: number };

const STEP_DURATION_SECONDS = 1.0;
const MAX_DURATION_SECONDS = 2.0;

const tabs: Array<{ id: AgentTab; label: string; description: string; icon: LucideIcon }> = [
  {
    id: 'list',
    label: 'Agent 列表',
    description: '查看在线状态、任务记录并推送单机更新',
    icon: Server,
  },
  {
    id: 'tokens',
    label: 'Agent 令牌',
    description: '维护 Agent 首次注册使用的访问令牌',
    icon: KeyRound,
  },
  {
    id: 'update',
    label: 'Agent 更新',
    description: '托管 Linux 二进制并向在线 Agent 推送更新',
    icon: RefreshCw,
  },
];

export function AgentsPage() {
  const [tab, setTab] = useState<AgentTab>('list');
  const [indicator, setIndicator] = useState<Indicator | null>(null);
  const [duration, setDuration] = useState(0);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const buttonRefs = useRef(new Map<AgentTab, HTMLButtonElement>());
  const activeIndex = Math.max(
    0,
    tabs.findIndex(item => item.id === tab)
  );
  const activeIndexRef = useRef(activeIndex);
  activeIndexRef.current = activeIndex;
  const previousIndexRef = useRef(activeIndex);
  const measuredRef = useRef(false);

  const measure = useCallback((index: number, animate: boolean) => {
    const item = tabs[index];
    const button = item ? buttonRefs.current.get(item.id) : undefined;
    if (!button) return;
    const step = Math.abs(index - previousIndexRef.current);
    setIndicator({
      x: button.offsetLeft,
      y: button.offsetTop,
      width: button.offsetWidth,
      height: button.offsetHeight,
    });
    setDuration(
      animate && measuredRef.current
        ? Math.min(step * STEP_DURATION_SECONDS, MAX_DURATION_SECONDS)
        : 0
    );
    previousIndexRef.current = index;
    measuredRef.current = true;
  }, []);

  useLayoutEffect(() => {
    measure(activeIndex, true);
  }, [activeIndex, measure]);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;
    const observer = new ResizeObserver(() => measure(activeIndexRef.current, false));
    observer.observe(container);
    return () => observer.disconnect();
  }, [measure]);

  return (
    <div className={cn('ns-page', tab === 'update' && 'ns-page-auto')}>
      <PageHeader
        className="mb-1"
        title="Agent 管理"
        description="维护 Agent 主机、注册令牌与版本分发"
      />

      <div ref={containerRef} className="ns-agent-tabs">
        {indicator ? (
          <span
            className="ns-agent-tab-indicator"
            style={{
              width: indicator.width,
              height: indicator.height,
              transform: `translate(${indicator.x}px, ${indicator.y}px)`,
              transitionDuration: `${duration}s`,
            }}
            aria-hidden="true"
          />
        ) : null}
        {tabs.map(item => {
          const Icon = item.icon;
          return (
            <AppTooltip key={item.id} label={item.description} className="inline-flex">
              <button
                ref={element => {
                  if (element) buttonRefs.current.set(item.id, element);
                  else buttonRefs.current.delete(item.id);
                }}
                type="button"
                onClick={() => setTab(item.id)}
                className={cn('ns-agent-tab', item.id === tab && 'ns-agent-tab-active')}
              >
                <Icon className="h-4 w-4" aria-hidden="true" />
                {item.label}
              </button>
            </AppTooltip>
          );
        })}
      </div>

      {tab === 'list' ? <AgentListPanel /> : null}
      {tab === 'tokens' ? <AgentTokenPanel /> : null}
      {tab === 'update' ? (
        <Card className="p-5">
          <AgentUpdatePanel />
        </Card>
      ) : null}
    </div>
  );
}
