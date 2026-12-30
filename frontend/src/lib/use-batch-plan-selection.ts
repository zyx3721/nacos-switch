import { useMemo, type Dispatch, type SetStateAction } from 'react';
import { toast } from 'sonner';
import type {
  BatchBundle,
  BatchPlanGroup,
  BatchPlanService,
  BatchPlanView,
  Instance,
} from '@/lib/api';
import { instanceKey } from '@/lib/utils';

type PlanInfo = {
  serviceName: string;
  group: BatchPlanGroup;
  totalGroups: number;
};

function currentPlanGroup(plan: BatchPlanService): BatchPlanGroup | undefined {
  return plan.groups.find(group => group.index === plan.currentGroup) ?? plan.groups[0];
}

function batchStateText(state: BatchPlanGroup['state']): string {
  switch (state) {
    case 'available':
      return '可操作';
    case 'pending_online':
      return '待上线';
    case 'completed':
      return '已完成';
    default:
      return '已锁定';
  }
}

export function batchPlanStateLabel(state: BatchPlanGroup['state']): string {
  switch (state) {
    case 'available':
      return '可操作：当前批次可执行上下线';
    case 'pending_online':
      return '待上线：该批次已下线，完成上线后解锁下一批';
    case 'completed':
      return '已完成：该批次本轮已完成';
    default:
      return '已锁定：请先完成前一批上线';
  }
}

export function useBatchPlanSelection({
  plans,
  bundles,
  instances,
  paged,
  selected,
  setSelected,
}: {
  plans: BatchPlanView;
  bundles?: BatchBundle[];
  instances: Instance[];
  paged: Instance[];
  selected: Set<string>;
  setSelected: Dispatch<SetStateAction<Set<string>>>;
}) {
  const addressToKey = useMemo(() => {
    const result = new Map<string, string>();
    for (const instance of instances) {
      result.set(`${instance.serviceName}|${instanceAddress(instance)}`, instanceKey(instance));
    }
    return result;
  }, [instances]);

  const bundleServicesByService = useMemo(() => {
    const map = new Map<string, string[]>();
    for (const bundle of bundles ?? []) {
      const services = Array.from(
        new Set((bundle.services ?? []).map(name => name.trim()).filter(Boolean))
      );
      if (services.length < 2) continue;
      for (const serviceName of services) {
        if (!map.has(serviceName)) map.set(serviceName, services);
      }
    }
    return map;
  }, [bundles]);

  const groupKeys = (serviceName: string, group: BatchPlanGroup): string[] =>
    group.addresses
      .map(address => addressToKey.get(`${serviceName}|${address}`))
      .filter((key): key is string => Boolean(key));

  const serviceKeys = (serviceName: string): string[] => {
    const plan = plans[serviceName];
    if (!plan) return [];
    return plan.groups.flatMap(group => groupKeys(serviceName, group));
  };

  const planInfo = (instance: Instance): PlanInfo | null => {
    const plan = plans[instance.serviceName];
    if (!plan) return null;
    const address = instanceAddress(instance);
    const group = plan.groups.find(item => item.addresses.includes(address));
    if (!group) return null;
    return { serviceName: instance.serviceName, group, totalGroups: plan.groups.length };
  };

  const selectablePagedKeys = useMemo(() => {
    const result = new Set<string>();
    const plannedServices = new Set<string>();
    for (const instance of paged) {
      if (!plans[instance.serviceName]) {
        result.add(instanceKey(instance));
      } else {
        plannedServices.add(instance.serviceName);
      }
    }
    for (const serviceName of plannedServices) {
      const plan = plans[serviceName];
      const current = plan ? currentPlanGroup(plan) : undefined;
      if (!current) continue;
      current.addresses.forEach(address => {
        const key = addressToKey.get(`${serviceName}|${address}`);
        if (key) result.add(key);
      });
    }
    return result;
  }, [addressToKey, paged, plans]);

  const allPagedSelected =
    selectablePagedKeys.size > 0 && [...selectablePagedKeys].every(key => selected.has(key));

  const toggleOne = (instance: Instance): boolean => {
    const info = planInfo(instance);
    if (!info) {
      const key = instanceKey(instance);
      setSelected(previous => {
        const next = new Set(previous);
        if (next.has(key)) next.delete(key);
        else next.add(key);
        return next;
      });
      return true;
    }
    const keys = groupKeys(info.serviceName, info.group);
    if (keys.length === 0) {
      toast.error(`${info.serviceName} 的分批计划地址与当前实例不匹配，请先更新环境配置`);
      return false;
    }
    const bundleServices = bundleServicesByService.get(info.serviceName);
    const fullySelected = keys.every(key => selected.has(key));
    if (fullySelected) {
      setSelected(previous => {
        const next = new Set(previous);
        keys.forEach(key => next.delete(key));
        for (const serviceName of bundleServices ?? []) {
          if (serviceName === info.serviceName) continue;
          const plan = plans[serviceName];
          const current = plan ? currentPlanGroup(plan) : undefined;
          if (!current) continue;
          groupKeys(serviceName, current).forEach(key => next.delete(key));
        }
        return next;
      });
      return true;
    }
    if (info.group.state === 'locked') {
      toast.error(
        `${info.serviceName} 第 ${info.group.index} 批尚未解锁，请先完成第 ${info.group.index - 1} 批上线`
      );
      return false;
    }
    const selections: Array<{ serviceName: string; keys: string[] }> = [
      { serviceName: info.serviceName, keys },
    ];
    if (bundleServices && bundleServices.length > 1) {
      const mismatched: string[] = [];
      const unavailable: string[] = [];
      for (const serviceName of bundleServices) {
        if (serviceName === info.serviceName) continue;
        const plan = plans[serviceName];
        if (!plan) {
          unavailable.push(`${serviceName}（未配置分批计划）`);
          continue;
        }
        const current = currentPlanGroup(plan);
        if (!current) {
          unavailable.push(`${serviceName}（缺少当前批次）`);
          continue;
        }
        const currentKeys = groupKeys(serviceName, current);
        if (currentKeys.length === 0) {
          unavailable.push(`${serviceName}（当前批次地址未匹配到实例）`);
          continue;
        }
        if (current.index !== info.group.index || current.state !== info.group.state) {
          mismatched.push(
            `${serviceName}（当前第 ${current.index}/${plan.groups.length} 批${batchStateText(current.state)}）`
          );
          continue;
        }
        selections.push({ serviceName, keys: currentKeys });
      }
      if (mismatched.length > 0) {
        toast.warning(`已跳过联动组内批次不一致的服务：${mismatched.join('、')}`);
      }
      if (unavailable.length > 0) {
        toast.warning(`已跳过联动组内无法联动的服务：${unavailable.join('、')}`);
      }
    }
    setSelected(previous => {
      const next = new Set(previous);
      for (const selection of selections) {
        serviceKeys(selection.serviceName).forEach(key => next.delete(key));
        selection.keys.forEach(key => next.add(key));
      }
      return next;
    });
    return true;
  };

  const toggleAll = () => {
    const plannedServices = new Set(
      paged.filter(instance => plans[instance.serviceName]).map(instance => instance.serviceName)
    );
    if (allPagedSelected) {
      setSelected(previous => {
        const next = new Set(previous);
        plannedServices.forEach(serviceName => {
          serviceKeys(serviceName).forEach(key => next.delete(key));
        });
        paged.forEach(instance => {
          if (!plans[instance.serviceName]) next.delete(instanceKey(instance));
        });
        return next;
      });
      return;
    }
    setSelected(previous => {
      const next = new Set(previous);
      plannedServices.forEach(serviceName => {
        serviceKeys(serviceName).forEach(key => next.delete(key));
        const plan = plans[serviceName];
        const current = plan ? currentPlanGroup(plan) : undefined;
        if (current) groupKeys(serviceName, current).forEach(key => next.add(key));
      });
      paged.forEach(instance => {
        if (!plans[instance.serviceName]) next.add(instanceKey(instance));
      });
      return next;
    });
  };

  const planSummary = (selectedInstances: Instance[]): string[] => {
    const selectedKeys = new Set(selectedInstances.map(instanceKey));
    const lines: string[] = [];
    for (const [serviceName, plan] of Object.entries(plans)) {
      const group = plan.groups.find(item =>
        item.addresses.some(address => {
          const key = addressToKey.get(`${serviceName}|${address}`);
          return key ? selectedKeys.has(key) : false;
        })
      );
      if (!group) continue;
      const total = plan.groups.reduce((sum, item) => sum + item.addresses.length, 0);
      const remaining = Math.max(0, total - group.addresses.length);
      lines.push(
        `${serviceName}：本次${group.label}，共 ${group.addresses.length} 个实例，保留 ${remaining} 个实例在线`
      );
    }
    return lines;
  };

  const badgeTone = (state: BatchPlanGroup['state']): 'blue' | 'green' | 'yellow' | 'purple' => {
    switch (state) {
      case 'available':
        return 'blue';
      case 'completed':
        return 'green';
      case 'pending_online':
        return 'yellow';
      default:
        return 'purple';
    }
  };

  return { allPagedSelected, toggleAll, toggleOne, planInfo, planSummary, badgeTone };
}

function instanceAddress(instance: Instance): string {
  return `${instance.ip}:${instance.port}`;
}
