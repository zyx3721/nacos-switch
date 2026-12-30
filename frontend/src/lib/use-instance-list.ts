import { useEffect, useMemo, useState, type Dispatch, type SetStateAction } from 'react';
import type { Instance } from '@/lib/api';
import { displayMetadata, type InstanceSortKey } from '@/lib/instance';
import { sortRows, type SortState } from '@/lib/table-sort';
import { instanceKey } from '@/lib/utils';
import { tableEffectivePageSize } from '@/components/ui/pagination-constants';

function instanceSortValue(instance: Instance, key: InstanceSortKey, index: number) {
  switch (key) {
    case 'index':
      return index;
    case 'serviceName':
      return instance.serviceName;
    case 'cluster':
      return instance.cluster;
    case 'address':
      return `${instance.ip}:${instance.port}`;
    case 'weight':
      return instance.weight;
  }
}

export function useInstanceList({
  instances,
  query,
  health,
  online,
  instanceType,
  sort,
  page,
  pageSize,
  selected,
  setSelected,
  hideUnselected,
}: {
  instances: Instance[];
  query: string;
  health: string;
  online: string;
  instanceType: string;
  sort: SortState<InstanceSortKey>;
  page: number;
  pageSize: number;
  selected: Set<string>;
  setSelected: Dispatch<SetStateAction<Set<string>>>;
  hideUnselected: boolean;
}) {
  const [selectedOnlyMode, setSelectedOnlyMode] = useState(false);
  const filtered = useMemo(() => {
    const keyword = query.trim().toLowerCase();
    return instances.filter(instance => {
      if (keyword) {
        const haystack = [
          instance.serviceName,
          instance.cluster,
          `${instance.ip}:${instance.port}`,
          String(instance.weight),
          displayMetadata(instance.metadata),
        ]
          .join(' ')
          .toLowerCase();
        if (!haystack.includes(keyword)) return false;
      }
      if (health === 'healthy' && !instance.healthy) return false;
      if (health === 'unhealthy' && instance.healthy) return false;
      if (online === 'online' && !instance.enabled) return false;
      if (online === 'offline' && instance.enabled) return false;
      if (instanceType === 'ephemeral' && !instance.ephemeral) return false;
      if (instanceType === 'persistent' && instance.ephemeral) return false;
      return true;
    });
  }, [instances, query, health, online, instanceType]);

  useEffect(() => {
    setSelected(previous => {
      if (previous.size === 0) return previous;
      const available = new Set(instances.map(instanceKey));
      const next = new Set<string>();
      for (const key of previous) {
        if (available.has(key)) next.add(key);
      }
      return next.size === previous.size ? previous : next;
    });
  }, [instances, setSelected]);

  const selectedInstances = useMemo(
    () => instances.filter(instance => selected.has(instanceKey(instance))),
    [instances, selected]
  );
  const selectedOnlyActive =
    hideUnselected && selectedOnlyMode && selectedInstances.length > 0;
  const visibleRows = selectedOnlyActive ? selectedInstances : filtered;
  const sortedRows = useMemo(
    () => sortRows(visibleRows, sort, instanceSortValue),
    [sort, visibleRows]
  );
  const exportSortedRows = useMemo(
    () => (selectedOnlyActive ? sortRows(filtered, sort, instanceSortValue) : sortedRows),
    [filtered, selectedOnlyActive, sort, sortedRows]
  );
  const effectivePageSize = tableEffectivePageSize(pageSize, sortedRows.length);
  const paged = useMemo(
    () => sortedRows.slice((page - 1) * effectivePageSize, page * effectivePageSize),
    [sortedRows, page, effectivePageSize]
  );

  return {
    filtered,
    selectedInstances,
    sortedRows,
    exportSortedRows,
    effectivePageSize,
    paged,
    setSelectedOnlyMode,
  };
}
