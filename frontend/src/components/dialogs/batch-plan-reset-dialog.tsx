import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { RefreshCw, RotateCcw } from 'lucide-react';
import { toast } from 'sonner';
import { api, type BatchPlanProgress, type BatchPlanResetResult } from '@/lib/api';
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
import { Badge, EmptyState, ErrorBox, Spinner } from '@/components/ui/primitives';
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog';

export function BatchPlanResetDialog({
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
  const [confirmServices, setConfirmServices] = useState<string[] | null>(null);

  const progressQuery = useQuery({
    queryKey: ['environment-batch-plan', environmentId],
    queryFn: () => api.get<BatchPlanProgress>(`/api/environments/${environmentId}/batch-plan`),
    enabled: open && Boolean(environmentId),
    retry: false,
  });

  const services = useMemo(
    () => (progressQuery.data?.services ?? []).filter(service => !service.initial),
    [progressQuery.data]
  );

  useEffect(() => {
    if (!open) {
      setSelected(new Set());
      setConfirmServices(null);
    }
  }, [open]);

  useEffect(() => {
    setSelected(previous => {
      const allowed = new Set(services.map(service => service.serviceName));
      const next = new Set([...previous].filter(name => allowed.has(name)));
      return next.size === previous.size ? previous : next;
    });
  }, [services]);

  const resetMutation = useMutation({
    mutationFn: (serviceNames: string[]) =>
      api.post<BatchPlanResetResult>(`/api/environments/${environmentId}/batch-plan/reset`, {
        services: serviceNames,
      }),
    onSuccess: (result, serviceNames) => {
      const names = result.resetServices.length ? result.resetServices : serviceNames;
      toast.success(
        names.length === 1
          ? `已将服务 ${names[0]} 的批次进度恢复为初始状态`
          : `已将 ${names.length} 个服务的批次进度恢复为初始状态`
      );
      setConfirmServices(null);
      setSelected(new Set());
      void queryClient.invalidateQueries({ queryKey: ['environment-batch-plan', environmentId] });
      void queryClient.invalidateQueries({ queryKey: ['instances', environmentId] });
    },
    onError: error => toast.error(`恢复失败：${formatErrorMessage(error, '恢复分批进度失败')}`),
  });

  const selectedServices = services
    .filter(service => selected.has(service.serviceName))
    .map(service => service.serviceName);
  const allSelected = services.length > 0 && selectedServices.length === services.length;
  const confirmLabel = confirmServices
    ? confirmServices.length > 3
      ? `${confirmServices.slice(0, 3).join('、')} 等 ${confirmServices.length} 个服务`
      : confirmServices.join('、')
    : '';

  const toggleOne = (serviceName: string) => {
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
    setSelected(new Set(services.map(service => service.serviceName)));
  };

  return (
    <>
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-2xl">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <RotateCcw className="h-4 w-4 text-[var(--ns-accent-strong)]" />
              恢复批次初始状态
            </DialogTitle>
            <DialogDescription>
              {environmentName || '当前环境'} · 仅列出批次进度不在初始状态的服务，恢复后回到第 1
              批可操作
            </DialogDescription>
          </DialogHeader>
          <DialogBody className="flex min-h-[220px] flex-col gap-3">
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
                <EmptyState
                  title="没有需要恢复的服务"
                  description="当前环境所有服务的批次进度均为第 1 批可操作"
                />
              </div>
            ) : (
              <>
                <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-3 py-2">
                  <label className="flex cursor-pointer items-center gap-2 text-sm font-medium text-[var(--ns-text)]">
                    <input
                      type="checkbox"
                      aria-label="全选待恢复服务"
                      checked={allSelected}
                      onChange={toggleAll}
                      className="h-4 w-4 cursor-pointer accent-blue-600"
                    />
                    全选
                  </label>
                  <span className="text-xs text-[var(--ns-text-muted)]">
                    共 {services.length} 个服务非初始状态 · 已选择 {selectedServices.length} 个
                  </span>
                </div>
                <div className="space-y-2">
                  {services.map(service => {
                    const checked = selected.has(service.serviceName);
                    const pendingOnline = service.phase === 'offlined';
                    return (
                      <div
                        key={service.serviceName}
                        className={cn(
                          'flex items-center gap-3 rounded-xl border border-[var(--ns-border)] bg-[var(--ns-popover-bg)] p-3 transition',
                          checked && 'border-[var(--ns-accent)] bg-[var(--ns-accent-soft)]'
                        )}
                      >
                        <input
                          type="checkbox"
                          aria-label={`选择 ${service.serviceName}`}
                          checked={checked}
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
                            恢复为第 1/{service.totalGroups} 批可操作
                          </p>
                        </div>
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => setConfirmServices([service.serviceName])}
                          disabled={resetMutation.isPending}
                        >
                          <RotateCcw /> 恢复
                        </Button>
                      </div>
                    );
                  })}
                </div>
              </>
            )}
          </DialogBody>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => onOpenChange(false)}
              disabled={resetMutation.isPending}
            >
              关闭
            </Button>
            <Button
              onClick={() => {
                if (selectedServices.length > 0) setConfirmServices(selectedServices);
              }}
              disabled={selectedServices.length === 0 || resetMutation.isPending}
            >
              恢复选中（{selectedServices.length}）
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={confirmServices !== null}
        title="恢复批次初始状态"
        description={`将 ${confirmLabel} 的批次进度恢复到第 1 批可操作`}
        detail="仅重置本平台保存的批次进度，不会改变 Nacos 实例当前上下线状态、nginx 注释或正在运行的任务；如有运行中的批次，建议等待完成后再恢复"
        confirmText="确认恢复"
        tone="danger"
        busy={resetMutation.isPending}
        onOpenChange={nextOpen => {
          if (!nextOpen) setConfirmServices(null);
        }}
        onConfirm={() => {
          if (confirmServices?.length) resetMutation.mutate(confirmServices);
        }}
      />
    </>
  );
}
