import { Fragment, useRef, type RefObject } from 'react';
import type { Agent } from '@/lib/api';
import { agentRoles } from '@/lib/agent-role';
import { AppTooltip } from '@/components/feedback/app-tooltip';

function agentLogConfigured(agent: Agent): boolean {
  return (
    Boolean(agent.serviceLogs && Object.keys(agent.serviceLogs).length > 0) ||
    Boolean(agent.logPaths?.length)
  );
}

function AgentLogTooltipContent({ agent }: { agent: Agent }) {
  const serviceEntries = agent.serviceLogs ? Object.entries(agent.serviceLogs) : [];
  if (serviceEntries.length > 0) {
    return (
      <span
        className="grid gap-x-2 leading-5"
        style={{ gridTemplateColumns: 'max-content minmax(0, 1fr)' }}
      >
        {serviceEntries.map(([service, path]) => (
          <Fragment key={`${service}:${path}`}>
            <span className="whitespace-nowrap text-right">{service}:</span>
            <span className="min-w-0" style={{ overflowWrap: 'anywhere' }}>
              {path}
            </span>
          </Fragment>
        ))}
      </span>
    );
  }
  const paths = agent.logPaths ?? [];
  if (paths.length === 0) {
    return null;
  }
  return (
    <span className="grid leading-5">
      {paths.map(path => (
        <span key={path} className="whitespace-nowrap">
          {path}
        </span>
      ))}
    </span>
  );
}

export function AgentRoleCell({
  agent,
  boundaryRef,
}: {
  agent: Agent;
  boundaryRef: RefObject<HTMLDivElement | null>;
}) {
  const cellRef = useRef<HTMLTableCellElement | null>(null);
  const logConfigured = agentLogConfigured(agent);

  return (
    <td ref={cellRef} className="px-4 py-3 text-[var(--ns-text)]">
      <div className="flex flex-wrap items-center justify-center gap-2">
        {agentRoles(agent).map(role =>
          role === 'service' && logConfigured ? (
            <AppTooltip
              key={role}
              label={<AgentLogTooltipContent agent={agent} />}
              anchorRef={cellRef}
              boundaryRef={boundaryRef}
              align="start"
              wrap
              maxWidth={720}
              maxHeight={240}
              contentClassName="leading-5"
            >
              <span className="cursor-help border-b border-dashed border-[var(--ns-border)] pb-0.5">
                {role}
              </span>
            </AppTooltip>
          ) : (
            <span key={role}>{role}</span>
          )
        )}
      </div>
    </td>
  );
}
