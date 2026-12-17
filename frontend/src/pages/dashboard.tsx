import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import {
  Activity,
  ChevronRight,
  Cpu,
  FileWarning,
  Gauge,
  Layers,
  Network,
  type LucideIcon,
} from 'lucide-react';
import { api, type AuditEntry, type DashboardData, type DashboardTrendPoint } from '@/lib/api';
import { formatTime } from '@/lib/utils';
import { auditModuleLabel, auditResultIsFailure, formatAuditTime } from '@/lib/audit';
import { Card, EmptyState, ErrorBox, PageHeader, Spinner } from '@/components/ui/primitives';
import { OperationStatusBadge } from '@/components/status';
import { TrendChart } from '@/components/dashboard/trend-chart';
import { StatusDonut, type DashboardStatusSummary } from '@/components/dashboard/status-donut';
import { AuditDetailsDialog } from '@/components/audit/audit-details-dialog';
import { AppTooltip } from '@/components/feedback/app-tooltip';

const moduleAccent: Record<string, string> = {
  instances: '#60a5fa',
  environments: '#34d399',
  nginx: '#fbbf24',
  agents: '#a78bfa',
  audit: '#f472b6',
  spug: '#22d3ee',
};

function buildStatusSummary(points: DashboardTrendPoint[]): DashboardStatusSummary[] {
  return points.reduce<DashboardStatusSummary[]>(
    (summary, point) => {
      summary[0].count += point.success;
      summary[1].count += point.partial;
      summary[2].count += point.failed;
      summary[3].count += point.running;
      return summary;
    },
    [
      { status: 'success', count: 0 },
      { status: 'partial', count: 0 },
      { status: 'failed', count: 0 },
      { status: 'running', count: 0 },
    ]
  );
}

export function DashboardPage() {
  const [selectedAudit, setSelectedAudit] = useState<AuditEntry | null>(null);
  const { data, isLoading, error } = useQuery({
    queryKey: ['dashboard'],
    queryFn: () => api.get<DashboardData>('/api/dashboard'),
    refetchInterval: 15000,
  });

  if (error) {
    return (
      <div className="space-y-5">
        <PageHeader title="概览" description="环境、Agent、Nginx 与操作审计的整体运行态势" />
        <ErrorBox message={(error as Error).message} />
      </div>
    );
  }

  if (isLoading || !data) {
    return (
      <div className="space-y-5">
        <PageHeader title="概览" description="环境、Agent、Nginx 与操作审计的整体运行态势" />
        <div className="flex items-center gap-2 text-sm text-[var(--ns-text-muted)]">
          <Spinner /> 加载中
        </div>
      </div>
    );
  }

  const statusSummary = buildStatusSummary(data.operationTrend);
  const batchTotal = statusSummary.reduce((total, item) => total + item.count, 0);
  const disabledEnvironments = data.environments.total - data.environments.enabled;
  const offlineAgents = data.agents.total - data.agents.online;
  const disabledTargets = data.nginxTargets.total - data.nginxTargets.enabled;

  return (
    <div className="flex min-h-0 flex-col gap-5">
      <PageHeader
        title="概览"
        description="环境、Agent、Nginx 与操作审计的整体运行态势"
        className="mb-0"
      />

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-3 xl:grid-cols-6">
        <StatCard
          to="/environments"
          icon={Layers}
          label="环境"
          value={`${data.environments.enabled} / ${data.environments.total}`}
          hint={`启用 ${data.environments.enabled} · 停用 ${disabledEnvironments}`}
          color="#38bdf8"
        />
        <StatCard
          to="/agents"
          icon={Cpu}
          label="Agent 在线"
          value={`${data.agents.online} / ${data.agents.total}`}
          hint={`离线 ${offlineAgents}`}
          color="#22d3ee"
        />
        <StatCard
          to="/nginx"
          icon={Network}
          label="Nginx 目标"
          value={`${data.nginxTargets.enabled} / ${data.nginxTargets.total}`}
          hint={`启用 ${data.nginxTargets.enabled} · 停用 ${disabledTargets}`}
          color="#a78bfa"
        />
        <StatCard
          icon={Activity}
          label="24 小时批次"
          value={String(data.operations24h.operations)}
          hint={`实例成功 ${data.operations24h.success} · 失败 ${data.operations24h.failed}`}
          color="#3b82f6"
        />
        <StatCard
          icon={Gauge}
          label="操作成功率"
          value={String(data.operations24h.successRate)}
          suffix="%"
          hint="基于实例执行结果"
          color="#fbbf24"
        />
        <StatCard
          to="/nginx"
          icon={FileWarning}
          label="未恢复注释"
          value={String(data.activeNginxChanges)}
          hint="nginx 地址需人工确认"
          color="#fb7185"
        />
      </div>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,2fr)_minmax(340px,1fr)]">
        <Panel
          title="操作趋势"
          extra={<span className="text-xs text-[var(--ns-text-muted)]">近 14 天</span>}
          className="min-h-[25rem]"
        >
          <TrendChart points={data.operationTrend} />
        </Panel>
        <Panel
          title="批次状态分布"
          extra={
            <span className="text-xs text-[var(--ns-text-muted)]">共 {batchTotal} 个批次</span>
          }
          className="min-h-[25rem]"
          bodyClassName="flex items-center px-5 py-4"
        >
          {batchTotal > 0 ? (
            <div className="w-full">
              <StatusDonut summary={statusSummary} total={batchTotal} />
            </div>
          ) : (
            <EmptyState title="暂无批次数据" description="执行批量上下线后在此查看状态分布" />
          )}
        </Panel>
      </div>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,2fr)_minmax(340px,1fr)]">
        <Panel
          title="最近操作"
          extra={
            <Link
              to="/audit"
              className="inline-flex items-center gap-1 text-xs text-[var(--ns-accent)] transition hover:underline"
            >
              查看全部 <ChevronRight size={13} />
            </Link>
          }
          className="h-[22rem]"
          bodyClassName="ns-hidden-scrollbar overscroll-contain overflow-auto"
        >
          {data.recentOperations.length === 0 ? (
            <div className="px-4 py-12 text-center text-xs text-[var(--ns-text-muted)]">
              暂无操作记录
            </div>
          ) : (
            <table className="ns-data-table w-full text-center text-sm">
              <thead>
                <tr>
                  <th className="whitespace-nowrap px-4 py-3 font-semibold">时间</th>
                  <th className="whitespace-nowrap px-4 py-3 font-semibold">环境</th>
                  <th className="whitespace-nowrap px-4 py-3 font-semibold">动作</th>
                  <th className="whitespace-nowrap px-4 py-3 font-semibold">实例</th>
                  <th className="whitespace-nowrap px-4 py-3 font-semibold">结果</th>
                  <th className="whitespace-nowrap px-4 py-3 font-semibold">来源</th>
                </tr>
              </thead>
              <tbody>
                {data.recentOperations.map(operation => (
                  <tr key={operation.id} className="ns-table-row-hover">
                    <td className="whitespace-nowrap px-4 py-3 text-[var(--ns-text-muted)]">
                      {formatTime(operation.startedAt)}
                    </td>
                    <td className="px-4 py-3 text-[var(--ns-text)]">{operation.envName || '-'}</td>
                    <td className="px-4 py-3 text-[var(--ns-text)]">
                      {operation.action === 'offline' ? '下线' : '上线'}
                    </td>
                    <td className="whitespace-nowrap px-4 py-3 text-[var(--ns-text-muted)]">
                      {operation.total}（成功 {operation.success} / 跳过 {operation.skipped} / 失败{' '}
                      {operation.failed}）
                    </td>
                    <td className="px-4 py-3">
                      <OperationStatusBadge status={operation.status} />
                    </td>
                    <td className="mono px-4 py-3 text-[var(--ns-text-muted)]">
                      {operation.sourceIp || '-'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Panel>

        <Panel
          title="最近审计"
          extra={
            <Link
              to="/audit"
              className="inline-flex items-center gap-1 text-xs text-[var(--ns-accent)] transition hover:underline"
            >
              查看全部 <ChevronRight size={13} />
            </Link>
          }
          className="h-[22rem]"
          bodyClassName="ns-hidden-scrollbar overscroll-contain overflow-y-auto"
        >
          {data.recentAudits.length === 0 ? (
            <div className="px-4 py-12 text-center text-xs text-[var(--ns-text-muted)]">
              暂无审计日志
            </div>
          ) : (
            <div>
              {data.recentAudits.map(item => {
                const failed = auditResultIsFailure(item.result);
                const accent = failed ? '#f87171' : (moduleAccent[item.module] ?? '#94a3b8');
                return (
                  <div
                    key={item.id}
                    className="border-b last:border-b-0"
                    style={{ borderColor: 'color-mix(in srgb, var(--ns-border) 60%, transparent)' }}
                  >
                    <button
                      type="button"
                      className="group relative block w-full cursor-pointer rounded-lg py-3 pl-4 pr-2.5 text-left transition duration-200 hover:bg-[var(--ns-control-bg)] focus-visible:bg-[var(--ns-control-bg)] focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-[var(--ns-accent)]"
                      onClick={() => setSelectedAudit(item)}
                    >
                      <span
                        aria-hidden="true"
                        className="absolute bottom-3 left-0 top-3 w-[3px] rounded-full transition-all duration-200 group-hover:bottom-2 group-hover:top-2 group-hover:w-[4px]"
                        style={{ background: accent, boxShadow: `0 0 10px ${accent}33` }}
                      />
                      <div className="flex items-center justify-between gap-3">
                        <div className="flex min-w-0 items-center gap-2">
                          <span className="truncate text-xs font-medium text-[var(--ns-text)] group-hover:text-[var(--ns-accent)]">
                            {item.action || '-'}
                          </span>
                          <span className="truncate text-[11px] text-[var(--ns-text-muted)]">
                            {item.target || '-'}
                          </span>
                          {failed ? (
                            <span className="shrink-0 text-[10px] text-[var(--ns-danger)]">
                              失败
                            </span>
                          ) : null}
                        </div>
                        <span className="flex shrink-0 items-center gap-1 text-[11px] text-[var(--ns-text-muted)]">
                          {formatAuditTime(item.at)}
                          <ChevronRight
                            size={13}
                            aria-hidden="true"
                            className="-translate-x-1 opacity-0 transition group-hover:translate-x-0 group-hover:opacity-100"
                          />
                        </span>
                      </div>
                      <AppTooltip
                        label={item.detail || '无详情'}
                        wrap
                        maxWidth={460}
                        maxHeight={180}
                        className="mt-1 block min-w-0"
                      >
                        <div className="truncate text-xs text-[var(--ns-text-muted)]">
                          <span style={{ color: accent }}>{auditModuleLabel(item.module)}</span>
                          <span> · {item.detail || '无详情'}</span>
                        </div>
                      </AppTooltip>
                    </button>
                  </div>
                );
              })}
            </div>
          )}
        </Panel>
      </div>

      <AuditDetailsDialog
        item={selectedAudit}
        onOpenChange={open => !open && setSelectedAudit(null)}
      />
    </div>
  );
}

function StatCard({
  to,
  icon: Icon,
  label,
  value,
  suffix,
  hint,
  color,
}: {
  to?: string;
  icon: LucideIcon;
  label: string;
  value: string;
  suffix?: string;
  hint: string;
  color: string;
}) {
  const content = (
    <Card className="ns-card-hover h-full min-h-[7.75rem] p-4">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs text-[var(--ns-text-muted)]">{label}</span>
        <span
          className="grid h-8 w-8 shrink-0 place-items-center rounded-lg"
          style={{ color, background: `${color}1f` }}
        >
          <Icon size={16} />
        </span>
      </div>
      <div className="mt-3 flex items-baseline gap-1">
        <span className="font-mono text-2xl font-semibold tabular-nums text-[var(--ns-text)]">
          {value}
        </span>
        {suffix ? <span className="text-sm text-[var(--ns-text-muted)]">{suffix}</span> : null}
      </div>
      <div className="mt-2 text-[11px] leading-4 text-[var(--ns-text-muted)]">{hint}</div>
    </Card>
  );
  return to ? (
    <Link to={to} className="group block min-w-0">
      {content}
    </Link>
  ) : (
    <div className="min-w-0">{content}</div>
  );
}

function Panel({
  title,
  extra,
  className = '',
  bodyClassName = '',
  children,
}: {
  title: string;
  extra?: React.ReactNode;
  className?: string;
  bodyClassName?: string;
  children: React.ReactNode;
}) {
  return (
    <Card className={`ns-card-hover flex min-h-0 flex-col overflow-hidden ${className}`}>
      <div
        className="flex shrink-0 items-center justify-between gap-3 border-b px-4 py-3"
        style={{ borderColor: 'var(--ns-border)' }}
      >
        <h2 className="text-sm font-semibold text-[var(--ns-text)]">{title}</h2>
        {extra}
      </div>
      <div className={`min-h-0 flex-1 ${bodyClassName}`}>{children}</div>
    </Card>
  );
}
