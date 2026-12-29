import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { RefreshCw, RotateCcw, SlidersHorizontal } from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  type BatchPlanAdjustItem,
  type BatchPlanAdjustResult,
  type BatchPlanProgress,
  type BatchPlanResetResult,
} from '@/lib/api';
import { formatErrorMessage } from '@/lib/error-message';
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
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';

export function BatchPlanAdjustDialog({
  open,
  environmentId,
  environmentName,
  onOpenChange,
}: {
  open: boolean;
  environmentId: number | null;
  environmentName: string;
  onOpenChange: (open: boolean) => void;
}) {
  const queryClient = useQueryClient();
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [targetGroup, setTargetGroup] = useState<number | null>(null);
  const [confirmResetServices, setConfirmResetServices] = useState<string[] | null>(null);
  const [confirmAdjust, setConfirmAdjust] = useState<{
    targetGroup: number;
    items: BatchPlanAdjustItem[];
  } | null>(null);

  const progressQuery = useQuery({
    queryKey: ['environment-batch-plan', environmentId],
    queryFn: () => api.get<BatchPlanProgress>(`/api/environments/${environmentId}/batch-plan`),
    enabled: open && Boolean(environmentId),
    retry: false,
  });

  const services = useMemo(() => progressQuery.data?.services ?? [], [progressQuery.data]);
  const selectedServices = useMemo(
    () => services.filter(service => selected.has(service.serviceName)),
    [services, selected]
  );
  const maxTargetGroup = selectedServices.length
    ? Math.min(...selectedServices.map(service => service.totalGroups))
    : 0;
  const adjustItems = useMemo(() => {
    if (targetGroup === null) return [];
    return selectedServices
      .filter(service => !(service.currentGroup === targetGroup && service.phase === 'idle'))
      .map(service => ({ serviceName: service.serviceName, targetGroup }));
  }, [selectedServices, targetGroup]);
  const resetServices = selectedServices
    .filter(service => !service.initial)
    .map(service => service.serviceName);

  useEffect(() => {
    if (!open) {
      setSelected(new Set());
      setTargetGroup(null);
      setConfirmResetServices(null);
      setConfirmAdjust(null);
    }
  }, [open]);

  useEffect(() => {
    setSelected(previous => {
      const allowed = new Set(services.map(service => service.serviceName));
      const next = new Set([...previous].filter(name => allowed.has(name)));
      return next.size === previous.size ? previous : next;
    });
  }, [services]);

  useEffect(() => {
    if (selectedServices.length === 0) {
      setTargetGroup(null);
      return;
    }
    setTargetGroup(previous => (previous !== null && previous > maxTargetGroup ? null : previous));
  }, [selectedServices, maxTargetGroup]);

  const resetMutation = useMutation({
    mutationFn: (serviceNames: string[]) =>
      api.post<BatchPlanResetResult>(`/api/environments/${environmentId}/batch-plan/reset`, {
        services: serviceNames,
      }),
    onSuccess: (result, serviceNames) => {
      const names = result.resetServices.length ? result.resetServices : serviceNames;
      toast.success(
        names.length === 1
          ? `已将服务 ${names[0]} 的批次进度恢复为第 1 批可操作`
          : `已将 ${names.length} 个服务的批次进度恢复为第 1 批可操作`
      );
      setConfirmResetServices(null);
      setSelected(new Set());
      setTargetGroup(null);
      void queryClient.invalidateQueries({ queryKey: ['environment-batch-plan', environmentId] });
      void queryClient.invalidateQueries({ queryKey: ['instances', environmentId] });
    },
    onError: error => toast.error(`恢复失败：${formatErrorMessage(error, '恢复分批进度失败')}`),
  });

  const adjustMutation = useMutation({
    mutationFn: (items: BatchPlanAdjustItem[]) =>
      api.post<BatchPlanAdjustResult>(`/api/environments/${environmentId}/batch-plan/adjust`, {
        items,
      }),
    onSuccess: (result, items) => {
      const updated = result.updated ?? [];
      if (updated.length === 1) {
        const item = updated[0];
        toast.success(
          `已将服务 ${item.serviceName} 调整为第 ${item.currentGroup}/${item.totalGroups} 批可操作`
        );
      } else {
        const group = updated[0]?.currentGroup ?? items[0]?.targetGroup;
        toast.success(`已将 ${updated.length || items.length} 个服务调整为第 ${group} 批可操作`);
      }
      setConfirmAdjust(null);
      setSelected(new Set());
      setTargetGroup(null);
      void queryClient.invalidateQueries({ queryKey: ['environment-batch-plan', environmentId] });
      void queryClient.invalidateQueries({ queryKey: ['instances', environmentId] });
    },
    onError: error => toast.error(`调整失败：${formatErrorMessage(error, '调整分批进度失败')}`),
  });

  const selectableServices = useMemo(
    () =>
      services.filter(
        service =>
          targetGroup === null || service.currentGroup !== targetGroup || service.phase !== 'idle'
      ),
    [services, targetGroup]
  );
  const allSelected =
    selectableServices.length > 0 &&
    selectableServices.every(service => selected.has(service.serviceName));
  const resetConfirmLabel = confirmResetServices
    ? confirmResetServices.length > 3
      ? `${confirmResetServices.slice(0, 3).join('、')} 等 ${confirmResetServices.length} 个服务`
      : confirmResetServices.join('、')
    : '';
  const adjustConfirmDescription =
    confirmAdjust === null
      ? ''
      : `将 ${confirmAdjust.items.length} 个服务调整为第 ${confirmAdjust.targetGroup} 批可操作`;
  const adjustConfirmDetail =
    confirmAdjust === null
      ? ''
      : '调整后目标批次之前的批次将显示为已完成，仅修改平台保存的批次进度，不会改变 Nacos 实例状态、nginx 注释、Spug 发布监控或运行中的任务';

  const toggleOne = (serviceName: string) => {
    const service = services.find(entry => entry.serviceName === serviceName);
    if (
      service &&
      targetGroup !== null &&
      service.currentGroup === targetGroup &&
      service.phase === 'idle'
    ) {
      return;
    }
    setSelected(previous => {
      const next = new Set(previous);
      if (next.has(serviceName)) {
        next.delete(serviceName);
      } else {
        next.add(serviceName);
      }
      return next;
    });
  };

  const toggleAll = () => {
    if (allSelected) {
      setSelected(new Set());
      return;
    }
    setSelected(new Set(selectableServices.map(service => service.serviceName)));
  };

  const handleTargetChange = (value: string) => {
    const nextGroup = Number(value) || null;
    setTargetGroup(nextGroup);
    if (nextGroup === null) return;
    setSelected(previous => {
      const next = new Set(previous);
      for (const service of services) {
        if (service.currentGroup === nextGroup && service.phase === 'idle') {
          next.delete(service.serviceName);
        }
      }
      return next.size === previous.size ? previous : next;
    });
  };

  return (
    <>
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-2xl">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <SlidersHorizontal className="h-4 w-4 text-[var(--ns-accent-strong)]" />
              调整分批进度
            </DialogTitle>
            <DialogDescription>
              {environmentName || '当前环境'} · 支持恢复第 1 批或手动指定某批可操作
            </DialogDescription>
          </DialogHeader>
          <DialogBody className="flex min-h-[260px] min-w-0 flex-1 flex-col gap-3 overflow-hidden">
            {progressQuery.isLoading ? (
              <div className="flex flex-1 items-center justify-center gap-2 text-sm text-[var(--ns-text-muted)]">
                <Spinner /> 加载分批进度
              </div>
            ) : progressQuery.error ? (
              <div className="flex flex-1 flex-col items-center justify-center gap-3">
                <ErrorBox message={formatErrorMessage(progressQuery.error, '加载分批进度失败')} />
                <Button variant="outline" size="sm" onClick={() => void progressQuery.refetch()}>
                  <RefreshCw /> 重试
                </Button>
              </div>
            ) : services.length === 0 ? (
              <div className="flex flex-1 items-center justify-center">
                <EmptyState title="暂无分批计划服务" description="当前环境未配置实例分批计划" />
              </div>
            ) : (
              <>
                <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-3 py-2">
                  <label className="flex cursor-pointer items-center gap-2 text-sm font-medium text-[var(--ns-text)]">
                    <input
                      type="checkbox"
                      aria-label="全选分批计划服务"
                      checked={allSelected}
                      onChange={toggleAll}
                      className="h-4 w-4 cursor-pointer accent-blue-600"
                    />
                    全选
                  </label>
                  <span className="text-xs text-[var(--ns-text-muted)]">
                    共 {services.length} 个计划服务 · 已选择 {selected.size} 个
                  </span>
                </div>
                <div className="ns-scroll-visible max-h-[46vh] min-h-0 flex-1 space-y-2 overflow-y-auto overscroll-contain px-1 pt-2 pb-1 [scrollbar-gutter:stable]">
                  {services.map(service => {
                    const checked = selected.has(service.serviceName);
                    const pendingOnline = service.phase === 'offlined';
                    return (
                      <div
                        key={service.serviceName}
                        onClick={() => toggleOne(service.serviceName)}
                        className={cn(
                          'flex cursor-pointer select-none items-center gap-3 rounded-xl border border-[var(--ns-border)] bg-[var(--ns-popover-bg)] p-3 transition duration-300 ease-out hover:-translate-y-0.5 hover:border-[var(--ns-accent)] hover:bg-[var(--ns-accent-soft)] hover:shadow-[0_10px_22px_rgba(37,99,235,0.14)] motion-reduce:transform-none motion-reduce:transition-none',
                          checked && 'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)]'
                        )}
                      >
                        <input
                          type="checkbox"
                          aria-label={`选择 ${service.serviceName}`}
                          checked={checked}
                          onClick={event => event.stopPropagation()}
                          onChange={() => toggleOne(service.serviceName)}
                          className="h-4 w-4 shrink-0 cursor-pointer accent-blue-600"
                        />
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="truncate text-sm font-medium text-[var(--ns-text)]">
                              {service.serviceName}
                            </span>
                            <Badge tone={pendingOnline ? 'yellow' : 'blue'}>
                              {pendingOnline
                                ? `第 ${service.currentGroup}/${service.totalGroups} 批待上线`
                                : `第 ${service.currentGroup}/${service.totalGroups} 批可操作`}
                            </Badge>
                            {service.currentGroup > 1 ? (
                              <Badge tone="green">已完成 {service.currentGroup - 1} 批</Badge>
                            ) : null}
                          </div>
                          <p className="mt-1 text-xs text-[var(--ns-text-muted)]">
                            可调整为第 1 至 {service.totalGroups} 批可操作
                          </p>
                        </div>
                        {service.initial ? null : (
                          <Button
                            variant="outline"
                            size="sm"
                            onClick={event => {
                              event.stopPropagation();
                              setConfirmResetServices([service.serviceName]);
                            }}
                            disabled={resetMutation.isPending || adjustMutation.isPending}
                          >
                            <RotateCcw /> 恢复为第 1 批
                          </Button>
                        )}
                      </div>
                    );
                  })}
                </div>
                <div className="shrink-0 rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)] p-3">
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="min-w-0">
                      <p className="text-sm font-medium text-[var(--ns-text)]">
                        将已选服务设为指定批次可操作
                      </p>
                      <p className="mt-1 text-xs text-[var(--ns-text-muted)]">
                        目标批次之前的批次将显示为已完成，已是目标批次可操作的服务不会提交
                      </p>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <div className="w-44">
                        <Select
                          aria-label="目标批次"
                          value={targetGroup === null ? '' : String(targetGroup)}
                          placeholder="选择目标批次"
                          disabled={selectedServices.length === 0 || adjustMutation.isPending}
                          emptyText="请先选择服务"
                          viewportClassName="ns-select-scrollbar max-h-52 overflow-y-auto overscroll-contain"
                          onChange={event => handleTargetChange(event.target.value)}
                        >
                          {Array.from({ length: maxTargetGroup }, (_value, index) => (
                            <option key={index + 1} value={String(index + 1)}>
                              第 {index + 1} 批
                            </option>
                          ))}
                        </Select>
                      </div>
                      <Button
                        size="sm"
                        onClick={() => {
                          if (targetGroup !== null && adjustItems.length > 0) {
                            setConfirmAdjust({ targetGroup, items: adjustItems });
                          }
                        }}
                        disabled={
                          targetGroup === null ||
                          adjustItems.length === 0 ||
                          adjustMutation.isPending
                        }
                      >
                        <SlidersHorizontal /> 设为可操作（{adjustItems.length}）
                      </Button>
                    </div>
                  </div>
                </div>
              </>
            )}
          </DialogBody>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => onOpenChange(false)}
              disabled={resetMutation.isPending || adjustMutation.isPending}
            >
              关闭
            </Button>
            <Button
              variant="outline"
              className="ns-btn-blue-soft"
              onClick={() => {
                if (resetServices.length > 0) setConfirmResetServices(resetServices);
              }}
              disabled={
                resetServices.length === 0 || resetMutation.isPending || adjustMutation.isPending
              }
            >
              恢复选中为第 1 批（{resetServices.length}）
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={confirmResetServices !== null}
        title="恢复批次初始状态"
        description={`将 ${resetConfirmLabel} 的批次进度恢复到第 1 批可操作`}
        detail="仅重置本平台保存的批次进度，不会改变 Nacos 实例当前上下线状态、nginx 注释或正在运行的任务；如有运行中的批次，建议等待完成后再恢复"
        confirmText="确认恢复"
        tone="danger"
        busy={resetMutation.isPending}
        onOpenChange={nextOpen => {
          if (!nextOpen) setConfirmResetServices(null);
        }}
        onConfirm={() => {
          if (confirmResetServices?.length) resetMutation.mutate(confirmResetServices);
        }}
      />
      <ConfirmDialog
        open={confirmAdjust !== null}
        title="手动调整分批进度"
        description={adjustConfirmDescription}
        detail={adjustConfirmDetail}
        confirmText="确认调整"
        tone="danger"
        busy={adjustMutation.isPending}
        onOpenChange={nextOpen => {
          if (!nextOpen) setConfirmAdjust(null);
        }}
        onConfirm={() => {
          if (confirmAdjust?.items.length) adjustMutation.mutate(confirmAdjust.items);
        }}
      />
    </>
  );
}
