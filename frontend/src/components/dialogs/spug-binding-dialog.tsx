import { memo, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { GripVertical, Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  type InstanceLoadResult,
  type SpugApp,
  type SpugBinding,
  type SpugDeploy,
  type SpugVersionInfo,
} from '@/lib/api';
import { cn } from '@/lib/utils';
import { SpugLogo } from '@/components/SpugLogo';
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
import { ServiceCombobox } from '@/components/ui/service-combobox';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { Badge, EmptyState, ErrorBox, Spinner } from '@/components/ui/primitives';
import type { EnvironmentForm } from '@/components/dialogs/environment-dialog';

type DraftRow = {
  key: number;
  serviceName: string;
  deployId: number;
};

const EMPTY_ROWS: DraftRow[] = [];
const EMPTY_DEPLOYS: SpugDeploy[] = [];

export function SpugBindingDialog({
  open,
  environmentId,
  form,
  cacheMinutes = 60,
  onOpenChange,
  onSave,
}: {
  open: boolean;
  environmentId: number | null;
  form: EnvironmentForm;
  cacheMinutes?: number;
  onOpenChange: (open: boolean) => void;
  onSave: (bindings: SpugBinding[]) => void;
}) {
  const [order, setOrder] = useState<number[]>([]);
  const [rowsByApp, setRowsByApp] = useState<Record<number, DraftRow[]>>({});
  const [initialized, setInitialized] = useState(false);
  const [dragIndex, setDragIndex] = useState<number | null>(null);
  const [overIndex, setOverIndex] = useState<number | null>(null);
  const listRef = useRef<HTMLDivElement | null>(null);
  const pointerYRef = useRef(0);
  const overIndexRef = useRef<number | null>(null);
  const cacheStaleTime = Math.max(1, cacheMinutes) * 60_000;

  const apps = useQuery({
    queryKey: ['spug-apps'],
    queryFn: () => api.get<{ items: SpugApp[]; versionInfo: SpugVersionInfo }>('/api/spug/apps'),
    enabled: open,
    retry: false,
    staleTime: cacheStaleTime,
  });

  const instances = useQuery({
    queryKey: ['spug-binding-instances', environmentId],
    queryFn: () =>
      api.get<InstanceLoadResult>(`/api/environments/${environmentId}/instances`),
    enabled: open && Boolean(environmentId),
    retry: false,
  });

  const deploys = useQuery({
    queryKey: ['spug-deploys'],
    queryFn: () => api.get<SpugDeploy[]>('/api/spug/deploys'),
    enabled: open,
    retry: false,
    staleTime: cacheStaleTime,
  });

  const deploysByApp = useMemo(() => {
    const grouped: Record<number, SpugDeploy[]> = {};
    for (const deploy of deploys.data ?? []) {
      (grouped[deploy.app_id] ??= []).push(deploy);
    }
    return grouped;
  }, [deploys.data]);

  const serviceNames = useMemo(
    () =>
      Array.from(new Set((instances.data?.instances ?? []).map(item => item.serviceName))).sort(
        (left, right) => left.localeCompare(right, 'zh-CN')
      ),
    [instances.data]
  );

  useEffect(() => {
    if (!open) {
      setInitialized(false);
      setOrder([]);
      setRowsByApp({});
      setDragIndex(null);
      setOverIndex(null);
      return;
    }
    if (initialized || !apps.data) return;
    const appIds = new Set(apps.data.items.map(app => app.id));
    const nextOrder: number[] = [];
    const nextRows: Record<number, DraftRow[]> = {};
    let key = 1;
    for (const binding of form.spugBindings ?? []) {
      if (!appIds.has(binding.appId) || nextRows[binding.appId]) continue;
      nextOrder.push(binding.appId);
      nextRows[binding.appId] = Object.entries(binding.serviceDeploys ?? {}).map(
        ([serviceName, deployId]) => ({
          key: key++,
          serviceName,
          deployId,
        })
      );
    }
    for (const app of apps.data.items) {
      if (nextRows[app.id]) continue;
      nextOrder.push(app.id);
      nextRows[app.id] = [];
    }
    setOrder(nextOrder);
    setRowsByApp(nextRows);
    setInitialized(true);
  }, [apps.data, form.spugBindings, initialized, open]);

  const updateRows = useCallback(
    (appId: number, updater: (rows: DraftRow[]) => DraftRow[]) => {
      setRowsByApp(previous => ({ ...previous, [appId]: updater(previous[appId] ?? []) }));
    },
    []
  );

  const addRow = useCallback(
    (appId: number) =>
      updateRows(appId, rows => [
        ...rows,
        { key: Date.now() + rows.length, serviceName: '', deployId: 0 },
      ]),
    [updateRows]
  );

  const updateRow = useCallback(
    (appId: number, key: number, patch: Partial<DraftRow>) =>
      updateRows(appId, rows => rows.map(row => (row.key === key ? { ...row, ...patch } : row))),
    [updateRows]
  );

  const removeRow = useCallback(
    (appId: number, key: number) =>
      updateRows(appId, rows => rows.filter(row => row.key !== key)),
    [updateRows]
  );

  const clearRows = useCallback(
    (appId: number) => updateRows(appId, () => []),
    [updateRows]
  );

  const reorder = useCallback((from: number, to: number) => {
    if (from === to) return;
    setOrder(previous => {
      const next = [...previous];
      const [moved] = next.splice(from, 1);
      next.splice(to, 0, moved);
      return next;
    });
  }, []);

  const resetDrag = useCallback(() => {
    setDragIndex(null);
    setOverIndex(null);
    overIndexRef.current = null;
  }, []);

  const startDrag = useCallback((index: number) => {
    overIndexRef.current = index;
    setDragIndex(index);
    setOverIndex(index);
  }, []);

  useEffect(() => {
    if (dragIndex === null) return;
    const findTarget = (x: number, y: number) => {
      const element = document.elementFromPoint(x, y)?.closest('[data-app-card]');
      if (!(element instanceof HTMLElement)) return null;
      const target = Number(element.dataset.appCard);
      return Number.isNaN(target) ? null : target;
    };
    const handlePointerMove = (event: PointerEvent) => {
      pointerYRef.current = event.clientY;
      event.preventDefault();
      const target = findTarget(event.clientX, event.clientY);
      if (target !== null) {
        overIndexRef.current = target;
        setOverIndex(target);
      }
    };
    const handlePointerUp = (event: PointerEvent) => {
      const target = findTarget(event.clientX, event.clientY) ?? overIndexRef.current;
      if (target !== null) reorder(dragIndex, target);
      resetDrag();
    };
    const handlePointerCancel = () => resetDrag();
    window.addEventListener('pointermove', handlePointerMove);
    window.addEventListener('pointerup', handlePointerUp);
    window.addEventListener('pointercancel', handlePointerCancel);
    return () => {
      window.removeEventListener('pointermove', handlePointerMove);
      window.removeEventListener('pointerup', handlePointerUp);
      window.removeEventListener('pointercancel', handlePointerCancel);
    };
  }, [dragIndex, reorder, resetDrag]);

  useEffect(() => {
    if (dragIndex === null) return;
    let frame = 0;
    const tick = () => {
      const container = listRef.current;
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
  }, [dragIndex]);

  const handleMove = useCallback(
    (index: number, target: number) => reorder(index, target - 1),
    [reorder]
  );

  useEffect(() => {
    if (dragIndex === null) return;
    const handleWheel = (event: WheelEvent) => {
      const container = listRef.current;
      if (!container) return;
      const rect = container.getBoundingClientRect();
      if (
        event.clientX < rect.left ||
        event.clientX > rect.right ||
        event.clientY < rect.top ||
        event.clientY > rect.bottom
      ) {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      container.scrollTop += event.deltaY;
    };
    document.addEventListener('wheel', handleWheel, { passive: false, capture: true });
    return () => document.removeEventListener('wheel', handleWheel, true);
  }, [dragIndex]);

  const totalServices = order.reduce(
    (total, appId) => total + (rowsByApp[appId]?.length ?? 0),
    0
  );

  const save = () => {
    const bindings: SpugBinding[] = [];
    const seen = new Set<string>();
    for (const appId of order) {
      const rows = rowsByApp[appId] ?? [];
      if (rows.length === 0) continue;
      const appName = apps.data?.items.find(app => app.id === appId)?.name ?? `#${appId}`;
      const serviceDeploys: Record<string, number> = {};
      for (const row of rows) {
        const serviceName = row.serviceName.trim();
        if (!serviceName) {
          toast.error(`请选择 ${appName} 的 Nacos 服务名`);
          return;
        }
        if (row.deployId <= 0) {
          toast.error(`服务 ${serviceName} 未选择发布配置`);
          return;
        }
        if (seen.has(serviceName)) {
          toast.error(`服务 ${serviceName} 重复绑定`);
          return;
        }
        seen.add(serviceName);
        serviceDeploys[serviceName] = row.deployId;
      }
      bindings.push({ appId, serviceDeploys });
    }
    onSave(bindings);
    onOpenChange(false);
  };

  const appItems = apps.data?.items ?? [];

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="h-[88vh] max-h-[900px] max-w-[1120px]">
        <DialogHeader>
          <div className="flex items-center gap-2">
            <SpugLogo size={20} className="text-[var(--ns-accent-strong)]" />
            <DialogTitle>Spug 发布联动</DialogTitle>
            {apps.data?.versionInfo.family ? (
              <Badge tone="blue">{apps.data.versionInfo.family}</Badge>
            ) : null}
          </div>
          <DialogDescription>
            按 Spug 应用分组绑定 Nacos 服务与发布配置，拖动卡片可调整顺序；仅已绑定服务的应用会保存顺序
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="flex min-h-0 flex-1 flex-col overflow-hidden">
          {apps.error ? (
            <div className="flex flex-1 items-center justify-center">
              <ErrorBox message={`读取 Spug 应用失败：${(apps.error as Error).message}`} />
            </div>
          ) : apps.isLoading ? (
            <div className="flex flex-1 items-center justify-center gap-2 text-sm text-[var(--ns-text-muted)]">
              <Spinner /> 加载 Spug 应用
            </div>
          ) : appItems.length === 0 ? (
            <div className="flex flex-1 items-center justify-center">
              <EmptyState
                title="没有可绑定的 Spug 应用"
                description="当前 Spug 没有任何应用可绑定实例服务"
              />
            </div>
          ) : (
            <div
              ref={listRef}
              className={cn(
                'ns-scroll-visible min-h-0 flex-1 space-y-3 overflow-y-auto pr-1',
                dragIndex !== null && 'select-none'
              )}
            >
              {deploys.error ? (
                <ErrorBox
                  message={`读取 Spug 发布配置失败：${(deploys.error as Error).message}`}
                />
              ) : null}
              {order.map((appId, index) => {
                const app = appItems.find(item => item.id === appId);
                if (!app) return null;
                return (
                  <BindingCard
                    key={app.id}
                    app={app}
                    index={index}
                    rows={rowsByApp[app.id] ?? EMPTY_ROWS}
                    serviceNames={serviceNames}
                    deployOptions={deploysByApp[app.id] ?? EMPTY_DEPLOYS}
                    deploysLoading={deploys.isLoading}
                    position={index + 1}
                    total={order.length}
                    dragging={dragIndex === index}
                    dragOver={overIndex === index && dragIndex !== index}
                    onMove={handleMove}
                    onAdd={addRow}
                    onClear={clearRows}
                    onRemove={removeRow}
                    onUpdate={updateRow}
                    onStartDrag={startDrag}
                  />
                );
              })}
            </div>
          )}
        </DialogBody>
        <DialogFooter>
          <span className="mr-auto text-xs text-[var(--ns-text-muted)]">
            共 {appItems.length} 个应用，已绑定 {totalServices} 个服务，保存环境后生效
          </span>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={save} disabled={apps.isLoading || Boolean(apps.error) || !appItems.length}>
            保存
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

const BindingCard = memo(function BindingCard({
  app,
  index,
  rows,
  serviceNames,
  deployOptions,
  deploysLoading,
  position,
  total,
  dragging,
  dragOver,
  onMove,
  onAdd,
  onClear,
  onRemove,
  onUpdate,
  onStartDrag,
}: {
  app: SpugApp;
  index: number;
  rows: DraftRow[];
  serviceNames: string[];
  deployOptions: SpugDeploy[];
  deploysLoading: boolean;
  position: number;
  total: number;
  dragging: boolean;
  dragOver: boolean;
  onMove: (index: number, target: number) => void;
  onAdd: (appId: number) => void;
  onClear: (appId: number) => void;
  onRemove: (appId: number, key: number) => void;
  onUpdate: (appId: number, key: number, patch: Partial<DraftRow>) => void;
  onStartDrag: (index: number) => void;
}) {
  return (
    <section
      data-app-card={index}
      className={cn(
        'rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)] p-3 transition',
        dragOver && 'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)]',
        dragging && 'opacity-50'
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <AppTooltip label="拖动调整应用顺序" placement="top">
            <button
              type="button"
              aria-label={`拖动调整 ${app.name} 顺序`}
              className="cursor-grab touch-none rounded p-0.5 text-[var(--ns-text-muted)] transition hover:bg-[var(--ns-accent-soft)] hover:text-[var(--ns-accent)] active:cursor-grabbing"
              onPointerDown={event => {
                event.preventDefault();
                event.stopPropagation();
                onStartDrag(index);
              }}
            >
              <GripVertical className="h-3.5 w-3.5" />
            </button>
          </AppTooltip>
          <span className="font-medium text-[var(--ns-text)]">{app.name}</span>
          {app.key ? (
            <AppTooltip label="标识符" placement="top">
              <Badge tone="green">{app.key}</Badge>
            </AppTooltip>
          ) : null}
          <Badge tone="blue">{rows.length} 个服务</Badge>
        </div>
        <div className="flex items-center gap-2">
          <div className="w-32 shrink-0">
            <Select
              aria-label={`${app.name} 排序`}
              value={String(position)}
              viewportClassName="ns-select-scrollbar max-h-102 overflow-y-auto overscroll-contain"
              onChange={event => onMove(index, Number(event.target.value))}
            >
              {Array.from({ length: total }, (_value, index) => (
                <option key={index} value={String(index + 1)}>
                  第 {index + 1} 位
                </option>
              ))}
            </Select>
          </div>
          <Button
            variant="outline"
            size="sm"
            className="ns-btn-accent-outline"
            onClick={() => onAdd(app.id)}
          >
            <Plus /> 添加服务
          </Button>
          {rows.length > 0 ? (
            <Button
              variant="outline"
              size="sm"
              className="ns-btn-danger"
              onClick={() => onClear(app.id)}
            >
              <Trash2 /> 清空绑定
            </Button>
          ) : null}
        </div>
      </div>
      <div className="mt-3 space-y-2">
        {rows.length === 0 ? (
          <p className="rounded-lg border border-dashed border-[var(--ns-border)] px-3 py-4 text-center text-xs text-[var(--ns-text-muted)]">
            暂无绑定，点击「添加服务」配置 Nacos 服务与发布配置
          </p>
        ) : (
          rows.map(row => (
            <div
              key={row.key}
              className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_40px] items-center gap-3"
            >
              <ServiceCombobox
                value={row.serviceName}
                onChange={value => onUpdate(app.id, row.key, { serviceName: value })}
                options={serviceNames}
                ariaLabel={`${app.name} Nacos 服务名`}
              />
              <Select
                value={row.deployId > 0 ? row.deployId : ''}
                placeholder={deploysLoading ? '加载中' : '请选择发布配置'}
                emptyText="暂无发布配置"
                viewportClassName="ns-select-scrollbar max-h-52 overflow-y-auto overscroll-contain"
                onChange={event =>
                  onUpdate(app.id, row.key, { deployId: Number(event.target.value) || 0 })
                }
                disabled={deploysLoading}
              >
                {deployOptions.map(deploy => (
                  <option key={deploy.id} value={deploy.id}>
                    {deploy.env_name || `配置 #${deploy.id}`} ·{' '}
                    {deploy.host_ids?.length ?? 0} 台
                    {deploy.is_audit ? ' · 需审核' : ''}
                  </option>
                ))}
              </Select>
              <Button
                variant="outline"
                size="icon"
                className="ns-btn-danger"
                aria-label={`删除 ${row.serviceName || app.name}`}
                onClick={() => onRemove(app.id, row.key)}
              >
                <Trash2 />
              </Button>
            </div>
          ))
        )}
      </div>
    </section>
  );
});
