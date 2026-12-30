import { useState } from 'react';
import { toast } from 'sonner';
import { api, type Instance, type Operation, type OperationItem } from '@/lib/api';
import { formatErrorMessage } from '@/lib/error-message';
import { instanceKey } from '@/lib/utils';
import { SpugLogo } from '@/components/SpugLogo';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { Button } from '@/components/ui/button';
import { SpugReleaseDialog } from '@/components/dialogs/spug-release-dialog';

type ActiveOperationsResponse = { items: Operation[] };
type OperationDetailResponse = { operation: Operation; items: OperationItem[] };

async function findProcessingOfflineInstance(
  envId: number,
  instances: Instance[]
): Promise<{ instance: Instance; operationId: number } | null> {
  const active = await api.get<ActiveOperationsResponse>('/api/operations/active');
  const offline = active.items.filter(
    operation => operation.envId === envId && operation.action === 'offline'
  );
  if (!offline.length) return null;
  const details = await Promise.all(
    offline.map(operation =>
      api
        .get<OperationDetailResponse>(`/api/operations/${operation.id}`)
        .then(detail => ({
          operationId: operation.id,
          keys: new Set(detail.items.map(instanceKey)),
        }))
    )
  );
  for (const instance of instances) {
    const key = instanceKey(instance);
    const match = details.find(detail => detail.keys.has(key));
    if (match) return { instance, operationId: match.operationId };
  }
  return null;
}

export function SpugReleaseAction({
  envId,
  instances,
  requireOffline = true,
  enabled,
}: {
  envId: number;
  instances: Instance[];
  requireOffline?: boolean;
  enabled: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [checking, setChecking] = useState(false);
  if (!enabled) return null;

  const openRelease = async () => {
    if (checking) return;
    setChecking(true);
    try {
      const processing = await findProcessingOfflineInstance(envId, instances);
      if (processing) {
        const { instance, operationId } = processing;
        toast.error(
          `服务 ${instance.serviceName} 的实例 ${instance.ip}:${instance.port} 正在处理下线操作（批次 #${operationId}），请等待下线完成后再创建发布申请`
        );
        return;
      }
      if (requireOffline) {
        const online = instances.find(instance => instance.enabled);
        if (online) {
          toast.error(
            `服务 ${online.serviceName} 的实例 ${online.ip}:${online.port} 仍在线，请先下线后再创建发布申请`
          );
          return;
        }
      }
      setOpen(true);
    } catch (error) {
      toast.error(formatErrorMessage(error, '检查下线任务失败，请稍后重试'));
    } finally {
      setChecking(false);
    }
  };

  return (
    <>
      <AppTooltip label="发布联动">
        <Button
          variant="outline"
          size="icon"
          className="ns-btn-accent-outline"
          aria-label="发布联动"
          onClick={() => void openRelease()}
          disabled={!instances.length || checking}
        >
          <SpugLogo size={16} />
        </Button>
      </AppTooltip>
      <SpugReleaseDialog
        open={open}
        envId={envId}
        instances={instances}
        onOpenChange={setOpen}
      />
    </>
  );
}
