import type { Agent } from '@/lib/api';

export function agentRoles(agent: Pick<Agent, 'role' | 'roles'>): string[] {
  if (agent.roles && agent.roles.length > 0) {
    return agent.roles;
  }
  return [agent.role || 'nginx'];
}

export function agentHasRole(agent: Pick<Agent, 'role' | 'roles'>, role: string): boolean {
  return agentRoles(agent).includes(role);
}
