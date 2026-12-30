import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react';
import { GripVertical, Link2, Plus, Trash2, X } from 'lucide-react';
import type { BatchBundle, BatchPlan } from '@/lib/api';
import { normalizeBatchBundles } from '@/lib/environment';
import { cn } from '@/lib/utils';
import { AppTooltip } from '@/components/feedback/app-tooltip';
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
import { Input } from '@/components/ui/input';
import { Badge } from '@/components/ui/primitives';

type DraftGroup = {
  key: number;
  name: string;
  services: string[];
};

type DragState = { kind: 'service'; serviceName: string; fromGroupKey: number | null } | null;

function sortServices(services: string[]): string[] {
  return [...services].sort((left, right) => left.localeCompare(right, 'zh-CN'));
}

export function BatchBundleDialog({
  open,
  plan,
  bundles,
  onOpenChange,
  onSave,
}: {
  open: boolean;
  plan: BatchPlan;
  bundles: BatchBundle[];
  onOpenChange: (open: boolean) => void;
  onSave: (bundles: BatchBundle[]) => void;
}) {
  const [groups, setGroups] = useState<DraftGroup[]>([]);
  const [drag, setDrag] = useState<DragState>(null);
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  const [dragGroupKey, setDragGroupKey] = useState<number | null>(null);
  const [dragOverGroupKey, setDragOverGroupKey] = useState<number | null>(null);
  const nextKeyRef = useRef(1);
  const groupsRef = useRef<HTMLDivElement>(null);
  const ungroupedRef = useRef<HTMLDivElement>(null);
  const pointerYRef = useRef(0);
  const dragOverGroupRef = useRef<number | null>(null);

  useEffect(() => {
    setDrag(null);
    setDropTarget(null);
    setDragGroupKey(null);
    setDragOverGroupKey(null);
    dragOverGroupRef.current = null;
    if (!open) {
      setGroups([]);
      return;
    }
    const normalized = normalizeBatchBundles(plan, bundles);
    setGroups(
      normalized.map(group => ({
        key: nextKeyRef.current++,
        name: group.name ?? '',
        services: [...group.services],
      }))
    );
  }, [open, plan, bundles]);

  const plannedServices = useMemo(
    () => Object.keys(plan).sort((left, right) => left.localeCompare(right, 'zh-CN')),
    [plan]
  );
  const groupedServices = useMemo(
    () => new Set(groups.flatMap(group => group.services)),
    [groups]
  );
  const ungroupedServices = useMemo(
    () => plannedServices.filter(serviceName => !groupedServices.has(serviceName)),
    [groupedServices, plannedServices]
  );
  const invalidGroups = useMemo(
    () => groups.filter(group => group.services.length < 2),
    [groups]
  );
  const duplicateNames = useMemo(() => {
    const counts = new Map<string, number>();
    for (const group of groups) {
      const name = group.name.trim();
      if (!name) continue;
      counts.set(name, (counts.get(name) ?? 0) + 1);
    }
    const result = new Set<string>();
    counts.forEach((count, name) => {
      if (count > 1) result.add(name);
    });
    return result;
  }, [groups]);
  const hasDuplicateNames = duplicateNames.size > 0;
  const canSave = invalidGroups.length === 0 && !hasDuplicateNames;

  const clearDrag = () => {
    setDrag(null);
    setDropTarget(null);
  };

  const resetGroupDrag = useCallback(() => {
    setDragGroupKey(null);
    setDragOverGroupKey(null);
    dragOverGroupRef.current = null;
  }, []);

  const startGroupDrag = useCallback((groupKey: number) => {
    dragOverGroupRef.current = groupKey;
    setDragGroupKey(groupKey);
    setDragOverGroupKey(groupKey);
  }, []);

  const moveGroupToTarget = useCallback((sourceKey: number, targetKey: number) => {
    setGroups(previous => {
      const sourceIndex = previous.findIndex(group => group.key === sourceKey);
      const targetIndex = previous.findIndex(group => group.key === targetKey);
      if (sourceIndex < 0 || targetIndex < 0 || sourceIndex === targetIndex) return previous;
      const next = [...previous];
      const [moved] = next.splice(sourceIndex, 1);
      next.splice(targetIndex, 0, moved);
      return next;
    });
  }, []);

  const startServiceDrag = (
    event: DragEvent<HTMLDivElement>,
    serviceName: string,
    fromGroupKey: number | null
  ) => {
    event.dataTransfer.effectAllowed = 'move';
    event.dataTransfer.setData('text/plain', `service:${serviceName}`);
    setDrag({ kind: 'service', serviceName, fromGroupKey });
  };

  const moveServiceToGroup = (
    serviceName: string,
    fromGroupKey: number | null,
    targetGroupKey: number
  ) => {
    if (fromGroupKey === targetGroupKey) return;
    setGroups(previous => {
      const next = previous.map(group => ({ ...group, services: [...group.services] }));
      if (fromGroupKey !== null) {
        const source = next.find(group => group.key === fromGroupKey);
        if (source) {
          source.services = source.services.filter(item => item !== serviceName);
        }
      }
      const target = next.find(group => group.key === targetGroupKey);
      if (!target) return previous;
      if (!target.services.includes(serviceName)) {
        target.services = sortServices([...target.services, serviceName]);
      }
      return next.filter(group => group.services.length > 0);
    });
  };

  const moveServiceToNewGroup = (
    serviceName: string,
    fromGroupKey: number | null
  ) => {
    const key = nextKeyRef.current++;
    setGroups(previous => {
      const next =
        fromGroupKey === null
          ? previous
          : previous.map(group =>
              group.key === fromGroupKey
                ? { ...group, services: group.services.filter(item => item !== serviceName) }
                : group
            );
      return [
        ...next.filter(group => group.services.length > 0),
        { key, name: '', services: [serviceName] },
      ];
    });
  };

  const updateGroupName = (groupKey: number, name: string) => {
    setGroups(previous =>
      previous.map(group => (group.key === groupKey ? { ...group, name } : group))
    );
  };

  const removeServiceFromGroup = (groupKey: number, serviceName: string) => {
    setGroups(previous =>
      previous
        .map(group =>
          group.key === groupKey
            ? { ...group, services: group.services.filter(item => item !== serviceName) }
            : group
        )
        .filter(group => group.services.length > 0)
    );
  };

  const removeGroup = (groupKey: number) => {
    setGroups(previous => previous.filter(group => group.key !== groupKey));
  };

  useEffect(() => {
    if (dragGroupKey === null) return;
    const findTarget = (x: number, y: number) => {
      const element = document.elementFromPoint(x, y)?.closest('[data-bundle-group]');
      if (!(element instanceof HTMLElement)) return null;
      const target = Number(element.dataset.bundleGroup);
      return Number.isNaN(target) ? null : target;
    };
    const handlePointerMove = (event: PointerEvent) => {
      pointerYRef.current = event.clientY;
      event.preventDefault();
      const target = findTarget(event.clientX, event.clientY);
      if (target !== null) {
        dragOverGroupRef.current = target;
        setDragOverGroupKey(target);
      }
    };
    const handlePointerUp = (event: PointerEvent) => {
      const target = findTarget(event.clientX, event.clientY) ?? dragOverGroupRef.current;
      if (target !== null) moveGroupToTarget(dragGroupKey, target);
      resetGroupDrag();
    };
    const handlePointerCancel = () => resetGroupDrag();
    window.addEventListener('pointermove', handlePointerMove);
    window.addEventListener('pointerup', handlePointerUp);
    window.addEventListener('pointercancel', handlePointerCancel);
    return () => {
      window.removeEventListener('pointermove', handlePointerMove);
      window.removeEventListener('pointerup', handlePointerUp);
      window.removeEventListener('pointercancel', handlePointerCancel);
    };
  }, [dragGroupKey, moveGroupToTarget, resetGroupDrag]);

  useEffect(() => {
    if (dragGroupKey === null) return;
    let frame = 0;
    const tick = () => {
      const container = groupsRef.current;
      if (container) {
        const rect = container.getBoundingClientRect();
        const y = pointerYRef.current;
        if (y > 0 && y < rect.top + 48) {
          container.scrollTop -= 12;
        } else if (y > rect.bottom - 48) {
          container.scrollTop += 12;
        }
      }
      frame = window.requestAnimationFrame(tick);
    };
    frame = window.requestAnimationFrame(tick);
    return () => window.cancelAnimationFrame(frame);
  }, [dragGroupKey]);

  useEffect(() => {
    if (dragGroupKey === null && drag === null) return;
    const handleWheel = (event: WheelEvent) => {
      const containers = [groupsRef.current, ungroupedRef.current].filter(
        (item): item is HTMLDivElement => Boolean(item)
      );
      for (const container of containers) {
        const rect = container.getBoundingClientRect();
        if (
          event.clientX < rect.left ||
          event.clientX > rect.right ||
          event.clientY < rect.top ||
          event.clientY > rect.bottom
        ) {
          continue;
        }
        event.preventDefault();
        event.stopPropagation();
        container.scrollTop += event.deltaY;
        return;
      }
    };
    document.addEventListener('wheel', handleWheel, { passive: false, capture: true });
    return () => document.removeEventListener('wheel', handleWheel, true);
  }, [drag, dragGroupKey]);

  const handleDragLeave = (event: DragEvent<HTMLDivElement>, target: string) => {
    if (event.currentTarget.contains(event.relatedTarget as Node | null)) return;
    if (dropTarget === target) setDropTarget(null);
  };

  const handleGroupDragOver = (event: DragEvent<HTMLDivElement>, group: DraftGroup) => {
    if (!drag || drag.fromGroupKey === group.key) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = 'move';
    if (dropTarget !== `group-${group.key}`) setDropTarget(`group-${group.key}`);
  };

  const handleGroupDrop = (event: DragEvent<HTMLDivElement>, group: DraftGroup) => {
    if (!drag || drag.fromGroupKey === group.key) return;
    event.preventDefault();
    moveServiceToGroup(drag.serviceName, drag.fromGroupKey, group.key);
    clearDrag();
  };

  const handleUngroupedDragOver = (event: DragEvent<HTMLDivElement>) => {
    if (drag?.kind !== 'service' || drag.fromGroupKey === null) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = 'move';
    if (dropTarget !== 'ungrouped') setDropTarget('ungrouped');
  };

  const handleUngroupedDrop = (event: DragEvent<HTMLDivElement>) => {
    if (drag?.kind !== 'service' || drag.fromGroupKey === null) {
      clearDrag();
      return;
    }
    event.preventDefault();
    removeServiceFromGroup(drag.fromGroupKey, drag.serviceName);
    clearDrag();
  };

  const handleNewGroupDragOver = (event: DragEvent<HTMLDivElement>) => {
    if (drag?.kind !== 'service') return;
    event.preventDefault();
    event.dataTransfer.dropEffect = 'move';
    if (dropTarget !== 'new-group') setDropTarget('new-group');
  };

  const handleNewGroupDrop = (event: DragEvent<HTMLDivElement>) => {
    if (drag?.kind !== 'service') return;
    event.preventDefault();
    moveServiceToNewGroup(drag.serviceName, drag.fromGroupKey);
    clearDrag();
  };

  const serviceDragProps = (serviceName: string, fromGroupKey: number | null) => ({
    draggable: true,
    onDragStart: (event: DragEvent<HTMLDivElement>) =>
      startServiceDrag(event, serviceName, fromGroupKey),
    onDragEnd: clearDrag,
  });

  const save = () => {
    if (!canSave) return;
    onSave(normalizeBatchBundles(plan, groups));
    onOpenChange(false);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="h-[min(680px,86vh)] max-w-[1040px]">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Link2 className="h-4 w-4 text-[var(--ns-accent-strong)]" />
            配置分批联动组
          </DialogTitle>
          <DialogDescription>
            拖动左侧服务到右侧联动组完成捆绑；拖动服务可在组间移动或拖回左侧移出，拖动组标题可调整顺序，组名可点击自定义
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="grid min-h-0 flex-1 grid-cols-1 gap-4 overflow-hidden md:grid-cols-[300px_1fr]">
          <div
            className={cn(
              'flex min-h-0 flex-col rounded-xl border border-[var(--ns-border)] bg-[var(--ns-surface-soft)] p-3 transition',
              dropTarget === 'ungrouped' &&
                'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)] ring-1 ring-[var(--ns-accent)]'
            )}
            onDragOver={handleUngroupedDragOver}
            onDragLeave={event => handleDragLeave(event, 'ungrouped')}
            onDrop={handleUngroupedDrop}
          >
            <div className="flex items-center justify-between gap-2 px-1 pb-2">
              <span className="text-sm font-medium text-[var(--ns-text)]">未分组服务</span>
              <Badge tone="slate">{ungroupedServices.length} 个</Badge>
            </div>
            <p className="px-1 pb-2 text-xs text-[var(--ns-text-muted)]">
              拖到右侧加入联动组；拖动组内服务到此可移出
            </p>
            <div
              ref={ungroupedRef}
              className="ns-scroll-visible min-h-0 flex-1 space-y-2 overflow-y-auto pr-1"
            >
              {ungroupedServices.length === 0 ? (
                <div className="rounded-lg border border-dashed border-[var(--ns-border)] px-3 py-6 text-center text-xs text-[var(--ns-text-muted)]">
                  全部分批服务已加入联动组
                </div>
              ) : (
                ungroupedServices.map(serviceName => (
                  <div
                    key={serviceName}
                    {...serviceDragProps(serviceName, null)}
                    className={cn(
                      'group flex cursor-grab select-none items-center gap-2 rounded-lg border border-[var(--ns-border)] bg-[var(--ns-popover-bg)] px-2.5 py-2 text-sm text-[var(--ns-text)] transition hover:border-[var(--ns-accent)] hover:bg-[var(--ns-accent-soft)] active:cursor-grabbing',
                      drag?.kind === 'service' &&
                        drag.serviceName === serviceName &&
                        drag.fromGroupKey === null &&
                        'opacity-50'
                    )}
                  >
                    <GripVertical className="h-3.5 w-3.5 shrink-0 text-[var(--ns-text-muted)] transition group-hover:text-[var(--ns-accent)]" />
                    <span className="truncate">{serviceName}</span>
                  </div>
                ))
              )}
            </div>
          </div>

          <div className="flex min-h-0 flex-col rounded-xl border border-[var(--ns-border)] bg-[var(--ns-surface-soft)] p-3">
            <div className="flex flex-wrap items-center justify-between gap-2 px-1 pb-2">
              <div className="flex items-center gap-2">
                <span className="text-sm font-medium text-[var(--ns-text)]">联动组</span>
                <Badge tone="blue">{groups.length} 组</Badge>
              </div>
              <span className="text-xs text-[var(--ns-text-muted)]">
                同组服务勾选时联动当前批次
              </span>
            </div>
            <div
              ref={groupsRef}
              className={cn(
                'ns-scroll-visible min-h-0 flex-1 space-y-3 overflow-y-auto p-1 pr-1.5',
                dragGroupKey !== null && 'select-none'
              )}
            >
              {groups.map((group, index) => {
                const draggingGroup = dragGroupKey === group.key;
                const groupTarget =
                  dragOverGroupKey === group.key && dragGroupKey !== group.key;
                const serviceTarget = dropTarget === `group-${group.key}`;
                return (
                  <div
                    key={group.key}
                    data-bundle-group={group.key}
                    className={cn(
                      'relative rounded-xl border border-[var(--ns-border)] bg-[var(--ns-popover-bg)] p-3 transition',
                      serviceTarget &&
                        'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)] ring-1 ring-[var(--ns-accent)]',
                      groupTarget && 'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)]',
                      group.services.length < 2 && 'border-amber-500/50',
                      draggingGroup && 'opacity-50'
                    )}
                    onDragOver={event => handleGroupDragOver(event, group)}
                    onDragLeave={event => handleDragLeave(event, `group-${group.key}`)}
                    onDrop={event => handleGroupDrop(event, group)}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-1.5">
                        <AppTooltip label="拖动调整联动组顺序" placement="top">
                          <button
                            type="button"
                            aria-label={`拖动调整联动组 ${index + 1} 顺序`}
                            className="cursor-grab touch-none rounded p-0.5 text-[var(--ns-text-muted)] transition hover:bg-[var(--ns-accent-soft)] hover:text-[var(--ns-accent)] active:cursor-grabbing"
                            onPointerDown={event => {
                              event.preventDefault();
                              event.stopPropagation();
                              startGroupDrag(group.key);
                            }}
                          >
                            <GripVertical className="h-3.5 w-3.5" />
                          </button>
                        </AppTooltip>
                        <Input
                          value={group.name}
                          onChange={event => updateGroupName(group.key, event.target.value)}
                          maxLength={64}
                          placeholder={`联动组 ${index + 1}`}
                          aria-label={`联动组 ${index + 1} 名称`}
                          className={cn(
                            'ns-bundle-name-input',
                            duplicateNames.has(group.name.trim()) && 'ns-bundle-name-invalid'
                          )}
                        />
                        <Badge tone={group.services.length >= 2 ? 'blue' : 'yellow'}>
                          {group.services.length} 个服务
                        </Badge>
                      </div>
                      <Button
                        size="sm"
                        variant="outline"
                        className="ns-btn-danger"
                        onClick={() => removeGroup(group.key)}
                      >
                        <Trash2 /> 删除
                      </Button>
                    </div>
                    <div
                      className={cn(
                        'mt-2.5 flex min-h-14 flex-wrap content-start gap-2 rounded-lg border border-dashed border-[var(--ns-border)] p-2 transition',
                        serviceTarget && 'border-[var(--ns-accent)] bg-[var(--ns-popover-bg)]'
                      )}
                    >
                      {group.services.map(serviceName => (
                        <div
                          key={serviceName}
                          {...serviceDragProps(serviceName, group.key)}
                          className={cn(
                            'group inline-flex cursor-grab select-none items-center gap-1 rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] py-1.5 pl-2 pr-1 text-xs text-[var(--ns-text)] transition hover:border-[var(--ns-accent)] hover:bg-[var(--ns-accent-soft)] active:cursor-grabbing',
                            drag?.kind === 'service' &&
                              drag.serviceName === serviceName &&
                              drag.fromGroupKey === group.key &&
                              'opacity-50'
                          )}
                        >
                          <GripVertical className="h-3 w-3 shrink-0 text-[var(--ns-text-muted)] group-hover:text-[var(--ns-accent)]" />
                          <span className="max-w-[160px] truncate">{serviceName}</span>
                          <button
                            type="button"
                            aria-label={`移出 ${serviceName}`}
                            className="cursor-pointer rounded p-0.5 text-[var(--ns-text-muted)] transition hover:bg-red-500/10 hover:text-[var(--ns-danger)]"
                            onClick={() => removeServiceFromGroup(group.key, serviceName)}
                          >
                            <X size={12} />
                          </button>
                        </div>
                      ))}
                      {group.services.length === 0 ? (
                        <span className="px-2 py-2 text-xs text-[var(--ns-text-muted)]">
                          将服务拖入此联动组
                        </span>
                      ) : null}
                    </div>
                    {group.services.length < 2 ? (
                      <p className="mt-2 text-xs text-[var(--ns-warning)]">
                        联动组至少需要 2 个服务，请继续拖入服务或删除该组
                      </p>
                    ) : null}
                  </div>
                );
              })}
              <div
                className={cn(
                  'flex cursor-default items-center justify-center gap-2 rounded-xl border border-dashed border-[var(--ns-border)] px-4 py-5 text-xs text-[var(--ns-text-muted)] transition',
                  dropTarget === 'new-group' &&
                    'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)] text-[var(--ns-accent-strong)] ring-1 ring-[var(--ns-accent)]'
                )}
                onDragOver={handleNewGroupDragOver}
                onDragLeave={event => handleDragLeave(event, 'new-group')}
                onDrop={handleNewGroupDrop}
              >
                <Plus className="h-4 w-4" />
                {groups.length === 0
                  ? '暂无联动组，拖动左侧服务到此处创建联动组'
                  : '拖动服务到此处创建新联动组'}
              </div>
            </div>
          </div>
        </DialogBody>
        <DialogFooter>
          <span
            className={cn(
              'mr-auto text-xs',
              invalidGroups.length > 0 || hasDuplicateNames
                ? 'text-[var(--ns-warning)]'
                : 'text-[var(--ns-text-muted)]'
            )}
          >
            {invalidGroups.length > 0
              ? `${invalidGroups.length} 个联动组不足 2 个服务，请继续拖入服务或删除该组`
              : hasDuplicateNames
                ? '存在重复的联动组名称，请修改后再保存'
                : '可拖动服务卡片调整分组，拖动组标题调整顺序，点击组名可自定义命名'}
          </span>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={save} disabled={!canSave}>
            保存
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
