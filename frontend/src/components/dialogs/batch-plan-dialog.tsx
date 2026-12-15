import { useEffect, useMemo, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { GripVertical, Layers, Plus, RefreshCw, RotateCcw, Trash2, TriangleAlert } from 'lucide-react';
import { toast } from 'sonner';
import { api, type BatchPlan, type Instance, type InstanceLoadResult } from '@/lib/api';
import { cn } from '@/lib/utils';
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
import { Select } from '@/components/ui/input';
import { Badge, EmptyState, ErrorBox, Spinner } from '@/components/ui/primitives';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import type { EnvironmentForm } from '@/components/dialogs/environment-dialog';

type ServiceDraft = {
  groups: string[][];
  unassigned: string[];
};

type DraftMap = Record<string, ServiceDraft>;

export function BatchPlanDialog({
  open,
  environmentId,
  form,
  plan,
  onOpenChange,
  onSave,
}: {
  open: boolean;
  environmentId: number | null;
  form: EnvironmentForm;
  plan: BatchPlan;
  onOpenChange: (open: boolean) => void;
  onSave: (plan: BatchPlan) => void;
}) {
  const [draft, setDraft] = useState<DraftMap>({});
  const [missing, setMissing] = useState<string[]>([]);
  const [draftReady, setDraftReady] = useState(false);
  const [dragItem, setDragItem] = useState<{ serviceName: string; index: number } | null>(null);
  const [dragOver, setDragOver] = useState<{ serviceName: string; index: number } | null>(null);
  const [addressDrag, setAddressDrag] = useState<{
    serviceName: string;
    address: string;
  } | null>(null);
  const [addressOver, setAddressOver] = useState<{
    serviceName: string;
    index: number;
  } | null>(null);

  const preview = useQuery({
    queryKey: [
      'batch-plan-preview',
      environmentId,
      form.version,
      form.serverUrl,
      form.namespace,
      form.group,
      form.cluster,
      form.username,
      open,
    ],
    queryFn: () =>
      api.post<InstanceLoadResult>('/api/environments/preview-instances', {
        ...form,
        envId: environmentId,
      }),
    enabled: open,
    retry: false,
  });

  const addressesByService = useMemo(() => {
    const result: Record<string, string[]> = {};
    for (const instance of preview.data?.instances ?? []) {
      const addresses = result[instance.serviceName] ?? [];
      addresses.push(`${instance.ip}:${instance.port}`);
      result[instance.serviceName] = addresses;
    }
    return result;
  }, [preview.data]);

  const services = useMemo(
    () =>
      Object.keys(addressesByService)
        .filter(serviceName => addressesByService[serviceName].length > 1)
        .sort((left, right) => left.localeCompare(right, 'zh-CN')),
    [addressesByService]
  );

  useEffect(() => {
    if (!open) {
      setDraft({});
      setMissing([]);
      setDraftReady(false);
      return;
    }
    if (!preview.data) return;
    const next: DraftMap = {};
    const missingAddresses: string[] = [];
    for (const serviceName of services) {
      const addresses = addressesByService[serviceName] ?? [];
      const existing = plan[serviceName];
      if (existing?.length) {
        const known = new Set(addresses);
        const groups = existing.map(group =>
          group.map(address => address.trim()).filter(address => known.has(address))
        );
        const assigned = new Set(groups.flat());
        const unassigned = addresses.filter(address => !assigned.has(address));
        for (const group of existing) {
          for (const address of group) {
            if (!known.has(address.trim())) {
              missingAddresses.push(`${serviceName} ${address}`);
            }
          }
        }
        next[serviceName] = { groups, unassigned };
        continue;
      }
      next[serviceName] = { groups: defaultGroups(addresses), unassigned: [] };
    }
    setDraft(next);
    setMissing(missingAddresses);
    setDraftReady(true);
  }, [addressesByService, open, plan, preview.data, services]);

  const errors = useMemo(
    () => validateDraft(draft, addressesByService),
    [addressesByService, draft]
  );

  const removedServices = useMemo(
    () => (draftReady ? services.filter(serviceName => !draft[serviceName]) : []),
    [draft, draftReady, services]
  );

  const moveAddress = (serviceName: string, address: string, target: number) => {
    setDraft(previous => {
      const current = previous[serviceName];
      if (!current) return previous;
      const groups = current.groups.map(group => group.filter(item => item !== address));
      let unassigned = current.unassigned.filter(item => item !== address);
      if (target >= 0 && groups[target]) {
        groups[target] = [...groups[target], address];
      } else {
        unassigned = [...unassigned, address];
      }
      return { ...previous, [serviceName]: { groups, unassigned } };
    });
  };

  const addGroup = (serviceName: string) => {
    setDraft(previous => {
      const current = previous[serviceName];
      if (!current) return previous;
      return {
        ...previous,
        [serviceName]: { ...current, groups: [...current.groups, []] },
      };
    });
  };

  const removeGroup = (serviceName: string, groupIndex: number) => {
    setDraft(previous => {
      const current = previous[serviceName];
      if (!current) return previous;
      const removed = current.groups[groupIndex] ?? [];
      const groups = current.groups.filter((_group, index) => index !== groupIndex);
      return {
        ...previous,
        [serviceName]: { groups, unassigned: [...current.unassigned, ...removed] },
      };
    });
  };

  const applyDefault = (serviceName: string) => {
    setDraft(previous => ({
      ...previous,
      [serviceName]: {
        groups: defaultGroups(addressesByService[serviceName] ?? []),
        unassigned: [],
      },
    }));
  };

  const restoreService = (serviceName: string) => {
    setDraft(previous => ({
      ...previous,
      [serviceName]: {
        groups: defaultGroups(addressesByService[serviceName] ?? []),
        unassigned: [],
      },
    }));
  };

  const reorderGroups = (serviceName: string, from: number, to: number) => {
    if (from === to) return;
    setDraft(previous => {
      const current = previous[serviceName];
      if (!current) return previous;
      const groups = [...current.groups];
      const [moved] = groups.splice(from, 1);
      groups.splice(to, 0, moved);
      return { ...previous, [serviceName]: { ...current, groups } };
    });
  };

  const removeService = (serviceName: string) => {
    setDraft(previous => {
      const next = { ...previous };
      delete next[serviceName];
      return next;
    });
  };

  const clearDragState = () => {
    setDragItem(null);
    setDragOver(null);
    setAddressDrag(null);
    setAddressOver(null);
  };

  const startAddressDrag = (serviceName: string, address: string) => {
    setDragItem(null);
    setDragOver(null);
    setAddressOver(null);
    setAddressDrag({ serviceName, address });
  };

  const save = () => {
    if (errors.length > 0) {
      toast.error('请先修正分批配置中的问题');
      return;
    }
    const result: BatchPlan = {};
    for (const serviceName of services) {
      const current = draft[serviceName];
      if (!current) continue;
      result[serviceName] = current.groups.map(group => [...group]);
    }
    onSave(result);
    onOpenChange(false);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent wide className="h-[88vh] max-h-[900px] max-w-[1120px]">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Layers className="h-4 w-4 text-[var(--ns-accent-strong)]" />
            实例分批配置
          </DialogTitle>
          <DialogDescription>
            {form.name || '当前环境'} · 仅显示实例数大于 1
            的服务；分组顺序即批次顺序，拖动分组左侧手柄可调整；按住地址卡片可拖到其他批次
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden">
          {preview.isLoading ? (
            <div className="flex flex-1 items-center justify-center gap-2 text-sm text-[var(--ns-text-muted)]">
              <Spinner /> 加载当前环境实例
            </div>
          ) : preview.error ? (
            <div className="flex flex-1 items-center justify-center">
              <ErrorBox message={(preview.error as Error).message} />
            </div>
          ) : services.length === 0 ? (
            <div className="flex flex-1 items-center justify-center">
              <EmptyState
                title="没有需要分批的服务"
                description="当前环境没有实例数大于 1 的服务"
              />
            </div>
          ) : (
            <div className="ns-scroll-visible min-h-0 flex-1 space-y-3 overflow-y-auto pr-1">
              {missing.length > 0 ? (
                <div className="ns-operation-banner ns-operation-banner-warning">
                  <p className="flex items-center gap-1.5 font-medium">
                    <TriangleAlert className="h-3.5 w-3.5" />
                    以下计划地址在当前实例中不存在，保存后将移除
                  </p>
                  <p className="mt-1 break-all text-xs">{missing.join('；')}</p>
                </div>
              ) : null}
              {Object.keys(draft).length === 0 ? (
                <div className="rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-4 py-8 text-center text-sm text-[var(--ns-text-muted)]">
                  已移除全部分批服务，可在下方恢复单个服务，或点击「应用分组」清除该环境的计划
                </div>
              ) : null}
              {services.map(serviceName => {
                const current = draft[serviceName];
                if (!current) return null;
                const isAddressTarget = (index: number) =>
                  addressOver?.serviceName === serviceName && addressOver.index === index;
                return (
                  <section
                    key={serviceName}
                    className="rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)] p-3"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <span className="font-medium text-[var(--ns-text)]">{serviceName}</span>
                        <Badge tone="blue">
                          {addressesByService[serviceName]?.length ?? 0} 个实例
                        </Badge>
                        <Badge tone="slate">{current.groups.length} 个分组</Badge>
                      </div>
                      <div className="flex items-center gap-2">
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => applyDefault(serviceName)}
                        >
                          <RefreshCw /> 默认分组
                        </Button>
                        <Button
                          variant="outline"
                          size="sm"
                          className="ns-btn-accent-outline"
                          onClick={() => addGroup(serviceName)}
                        >
                          <Plus /> 新增分组
                        </Button>
                        <AppTooltip label="移除后可在尾处恢复" placement="top">
                          <Button
                            variant="outline"
                            size="sm"
                            className="ns-btn-danger"
                            onClick={() => removeService(serviceName)}
                          >
                            <Trash2 /> 移除分批
                          </Button>
                        </AppTooltip>
                      </div>
                    </div>
                    <div className="mt-3 grid gap-2 lg:grid-cols-2">
                      {current.groups.map((group, groupIndex) => (
                        <div
                          key={groupIndex}
                          className={cn(
                            'rounded-lg border border-[var(--ns-border)] bg-[var(--ns-popover-bg)] p-2.5 transition',
                            group.length === 0 && 'border-dashed border-[var(--ns-warning)]',
                            dragOver?.serviceName === serviceName &&
                              dragOver.index === groupIndex &&
                              'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)]',
                            isAddressTarget(groupIndex) &&
                              'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)] ring-1 ring-[var(--ns-accent)]',
                            dragItem?.serviceName === serviceName &&
                              dragItem.index === groupIndex &&
                              'opacity-50'
                          )}
                          onDragOver={event => {
                            if (dragItem?.serviceName === serviceName) {
                              event.preventDefault();
                              event.dataTransfer.dropEffect = 'move';
                              if (dragOver?.index !== groupIndex) {
                                setDragOver({ serviceName, index: groupIndex });
                              }
                              return;
                            }
                            if (addressDrag?.serviceName !== serviceName) return;
                            event.preventDefault();
                            event.dataTransfer.dropEffect = 'move';
                            if (
                              addressOver?.serviceName !== serviceName ||
                              addressOver.index !== groupIndex
                            ) {
                              setAddressOver({ serviceName, index: groupIndex });
                            }
                          }}
                          onDragLeave={event => {
                            if (event.currentTarget.contains(event.relatedTarget as Node | null)) {
                              return;
                            }
                            if (
                              dragOver?.serviceName === serviceName &&
                              dragOver.index === groupIndex
                            ) {
                              setDragOver(null);
                            }
                            if (
                              addressOver?.serviceName === serviceName &&
                              addressOver.index === groupIndex
                            ) {
                              setAddressOver(null);
                            }
                          }}
                          onDrop={event => {
                            event.preventDefault();
                            if (addressDrag?.serviceName === serviceName) {
                              moveAddress(serviceName, addressDrag.address, groupIndex);
                              clearDragState();
                              return;
                            }
                            if (dragItem?.serviceName === serviceName) {
                              reorderGroups(serviceName, dragItem.index, groupIndex);
                            }
                            clearDragState();
                          }}
                        >
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex items-center gap-1.5">
                              <AppTooltip label="拖动调整批次顺序" placement="top">
                                <button
                                  type="button"
                                  draggable
                                  aria-label={`拖动调整第 ${groupIndex + 1} 批顺序`}
                                  className="cursor-grab rounded p-0.5 text-[var(--ns-text-muted)] transition hover:bg-[var(--ns-accent-soft)] hover:text-[var(--ns-accent)] active:cursor-grabbing"
                                  onDragStart={event => {
                                    event.dataTransfer.effectAllowed = 'move';
                                    event.dataTransfer.setData(
                                      'text/plain',
                                      `${serviceName}:${groupIndex}`
                                    );
                                    setDragItem({ serviceName, index: groupIndex });
                                  }}
                                  onDragEnd={clearDragState}
                                >
                                  <GripVertical className="h-3.5 w-3.5" />
                                </button>
                              </AppTooltip>
                              <span className="text-xs font-semibold text-[var(--ns-text)]">
                                第 {groupIndex + 1} 批
                              </span>
                            </div>
                            <div className="flex items-center gap-1.5">
                              <Badge tone="slate">{group.length} 个</Badge>
                              <AppTooltip
                                label={
                                  current.groups.length <= 2
                                    ? '至少保留 2 个批次'
                                    : '删除该批次'
                                }
                                placement="top"
                              >
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  aria-label={`删除第 ${groupIndex + 1} 批`}
                                  onClick={() => removeGroup(serviceName, groupIndex)}
                                  disabled={current.groups.length <= 2}
                                >
                                  <Trash2 />
                                </Button>
                              </AppTooltip>
                            </div>
                          </div>
                          <div className="mt-2 space-y-1.5">
                            {group.map(address => (
                              <AddressRow
                                key={address}
                                address={address}
                                groupIndex={groupIndex}
                                groupCount={current.groups.length}
                                dragging={
                                  addressDrag?.serviceName === serviceName &&
                                  addressDrag.address === address
                                }
                                onDragStart={() => startAddressDrag(serviceName, address)}
                                onDragEnd={clearDragState}
                                onChange={target => moveAddress(serviceName, address, target)}
                              />
                            ))}
                            {group.length === 0 ? (
                              <p className="py-2 text-center text-xs text-[var(--ns-text-muted)]">
                                请将地址移入本组
                              </p>
                            ) : null}
                          </div>
                        </div>
                      ))}
                    </div>
                    {current.unassigned.length > 0 ? (
                      <div
                        className={cn(
                          'mt-2 rounded-lg border p-2.5 transition',
                          isAddressTarget(-1)
                            ? 'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)] ring-1 ring-[var(--ns-accent)]'
                            : 'border-[var(--ns-warning)] bg-[color-mix(in_srgb,var(--ns-warning)_8%,transparent)]'
                        )}
                        onDragOver={event => {
                          if (addressDrag?.serviceName !== serviceName) return;
                          event.preventDefault();
                          event.dataTransfer.dropEffect = 'move';
                          if (!isAddressTarget(-1)) {
                            setAddressOver({ serviceName, index: -1 });
                          }
                        }}
                        onDragLeave={event => {
                          if (event.currentTarget.contains(event.relatedTarget as Node | null)) {
                            return;
                          }
                          if (isAddressTarget(-1)) setAddressOver(null);
                        }}
                        onDrop={event => {
                          if (addressDrag?.serviceName !== serviceName) return;
                          event.preventDefault();
                          moveAddress(serviceName, addressDrag.address, -1);
                          clearDragState();
                        }}
                      >
                        <p className="text-xs font-semibold text-[var(--ns-warning)]">
                          未分组 · {current.unassigned.length} 个
                        </p>
                        <div className="mt-2 grid gap-1.5 lg:grid-cols-2">
                          {current.unassigned.map(address => (
                            <AddressRow
                              key={address}
                              address={address}
                              groupIndex={-1}
                              groupCount={current.groups.length}
                              dragging={
                                addressDrag?.serviceName === serviceName &&
                                addressDrag.address === address
                              }
                              onDragStart={() => startAddressDrag(serviceName, address)}
                              onDragEnd={clearDragState}
                              onChange={target => moveAddress(serviceName, address, target)}
                            />
                          ))}
                        </div>
                      </div>
                    ) : null}
                  </section>
                );
              })}
              {removedServices.length > 0 ? (
                <div className="rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)] p-3">
                  <p className="text-xs font-medium text-[var(--ns-text-muted)]">
                    已移除分批的服务，可点击恢复
                  </p>
                  <div className="mt-2 flex flex-wrap gap-2">
                    {removedServices.map(serviceName => (
                      <Button
                        key={serviceName}
                        variant="outline"
                        size="sm"
                        className="ns-btn-transparent"
                        onClick={() => restoreService(serviceName)}
                      >
                        <RotateCcw /> 恢复 {serviceName}
                      </Button>
                    ))}
                  </div>
                </div>
              ) : null}
              {errors.length > 0 ? (
                <div className="ns-operation-banner ns-operation-banner-danger">
                  <p className="font-medium">保存前请修正：</p>
                  <ul className="mt-1 list-inside list-disc space-y-0.5 text-xs">
                    {errors.map(error => (
                      <li key={error}>{error}</li>
                    ))}
                  </ul>
                </div>
              ) : null}
            </div>
          )}
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button
            onClick={save}
            disabled={preview.isLoading || Boolean(preview.error) || errors.length > 0}
          >
            应用分组
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function AddressRow({
  address,
  groupIndex,
  groupCount,
  dragging,
  onDragStart,
  onDragEnd,
  onChange,
}: {
  address: string;
  groupIndex: number;
  groupCount: number;
  dragging: boolean;
  onDragStart: () => void;
  onDragEnd: () => void;
  onChange: (target: number) => void;
}) {
  const selectDragBlocked = useRef(false);
  return (
    <div
      draggable
      onMouseDown={event => {
        selectDragBlocked.current = Boolean(
          (event.target as HTMLElement).closest('[data-address-select]')
        );
      }}
      onDragStart={event => {
        if (selectDragBlocked.current) {
          event.preventDefault();
          return;
        }
        event.dataTransfer.effectAllowed = 'move';
        event.dataTransfer.setData('text/plain', address);
        onDragStart();
      }}
      onDragEnd={() => {
        selectDragBlocked.current = false;
        onDragEnd();
      }}
      className={cn(
        'group flex select-none items-center justify-between gap-2 rounded-md border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-2 py-1.5 transition',
        dragging
          ? 'cursor-grabbing opacity-40 ring-1 ring-[var(--ns-accent)]'
          : 'cursor-grab hover:border-[var(--ns-accent)]'
      )}
    >
      <AppTooltip label="按住拖动到其他批次" placement="top" className="block min-w-0 flex-1">
        <div className="flex min-w-0 items-center gap-1.5">
          <GripVertical className="h-3.5 w-3.5 shrink-0 text-[var(--ns-text-muted)] transition group-hover:text-[var(--ns-accent)]" />
          <span className="mono min-w-0 truncate text-[11px] text-[var(--ns-text)]">{address}</span>
        </div>
      </AppTooltip>
      <div
        data-address-select
        className="w-[108px] shrink-0 cursor-default"
        onDragStart={event => event.stopPropagation()}
      >
        <Select
          aria-label={`${address} 所属分组`}
          value={String(groupIndex)}
          onChange={event => onChange(Number(event.target.value))}
        >
          <option value="-1">未分组</option>
          {Array.from({ length: groupCount }, (_value, index) => (
            <option key={index} value={String(index)}>
              第 {index + 1} 批
            </option>
          ))}
        </Select>
      </div>
    </div>
  );
}

function defaultGroups(addresses: string[]): string[][] {
  if (addresses.length <= 1) return [addresses];
  return [addresses.slice(0, -1), addresses.slice(-1)];
}

function validateDraft(draft: DraftMap, addressesByService: Record<string, string[]>): string[] {
  const errors: string[] = [];
  for (const [serviceName, current] of Object.entries(draft)) {
    const total = addressesByService[serviceName]?.length ?? 0;
    if (total > 1 && current.groups.length < 2) {
      errors.push(`${serviceName} 至少需要 2 个分组`);
    }
    if (current.groups.some(group => group.length === 0)) {
      errors.push(`${serviceName} 存在空分组`);
    }
    if (current.unassigned.length > 0) {
      errors.push(`${serviceName} 还有 ${current.unassigned.length} 个实例未分组`);
    }
    if (current.groups.some(group => group.length >= total && total > 1)) {
      errors.push(`${serviceName} 有分组包含了全部实例`);
    }
    const assigned = new Set(current.groups.flat());
    if (assigned.size !== total) {
      errors.push(`${serviceName} 的实例分组数量与实例总数不一致`);
    }
  }
  return errors;
}
