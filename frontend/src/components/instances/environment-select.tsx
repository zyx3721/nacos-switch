import { useMemo } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { api, type Environment } from '@/lib/api';
import { Select } from '@/components/ui/input';

function orderEnvironments(items: Environment[]): Environment[] {
  return [...items].sort((left, right) => {
    if (left.enabled !== right.enabled) {
      return left.enabled ? -1 : 1;
    }
    const leftOrder = left.sortOrder ?? 0;
    const rightOrder = right.sortOrder ?? 0;
    if (leftOrder !== rightOrder) {
      return leftOrder - rightOrder;
    }
    return left.name.localeCompare(right.name, 'zh-CN', { numeric: true });
  });
}

export function EnvironmentSelect({
  environments,
  value,
  onChange,
}: {
  environments: Environment[];
  value: number | null;
  onChange: (value: number | null) => void;
}) {
  const queryClient = useQueryClient();
  const orderedEnvironments = useMemo(() => orderEnvironments(environments), [environments]);

  const reorderEnvironments = useMutation({
    mutationFn: (ids: number[]) =>
      api.put<{ reordered: boolean }>('/api/environments/reorder', { ids }),
    onMutate: async ids => {
      await queryClient.cancelQueries({ queryKey: ['environments'] });
      const previous = queryClient.getQueryData<Environment[]>(['environments']);
      if (previous) {
        const order = new Map(ids.map((id, index) => [id, index + 1]));
        queryClient.setQueryData<Environment[]>(
          ['environments'],
          previous.map(item => {
            const sortOrder = order.get(item.id);
            return sortOrder ? { ...item, sortOrder } : item;
          })
        );
      }
      return { previous };
    },
    onError: (error, _ids, context) => {
      if (context?.previous) {
        queryClient.setQueryData(['environments'], context.previous);
      }
      toast.error(`环境排序保存失败：${(error as Error).message}`);
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: ['environments'] });
    },
  });

  return (
    <div className="flex items-center gap-2">
      <span className="shrink-0 text-sm font-medium text-[var(--ns-text)]">环境</span>
      <div className="w-75">
        <Select
          aria-label="环境"
          value={value ?? ''}
          placeholder="选择环境"
          clearable
          onReorder={values => {
            const ids = values.map(Number).filter(id => Number.isFinite(id) && id > 0);
            if (ids.length) {
              reorderEnvironments.mutate(ids);
            }
          }}
          onChange={event => onChange(Number(event.target.value) || null)}
        >
          {orderedEnvironments.length ? (
            orderedEnvironments.map(item => (
              <option
                key={item.id}
                value={item.id}
                disabled={!item.enabled}
                title={`${item.name} · ${item.serverUrl}`}
              >
                {item.name} · {item.serverUrl}
              </option>
            ))
          ) : (
            <option value="__none__" disabled>
              暂无环境名称
            </option>
          )}
        </Select>
      </div>
    </div>
  );
}
