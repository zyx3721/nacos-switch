import { useState } from 'react';
import { toast } from 'sonner';
import type { Instance } from '@/lib/api';
import { SpugLogo } from '@/components/SpugLogo';
import { Button } from '@/components/ui/button';
import { SpugReleaseDialog } from '@/components/dialogs/spug-release-dialog';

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
  if (!enabled) return null;

  const openRelease = () => {
    if (!requireOffline) {
      setOpen(true);
      return;
    }
    const online = instances.find(instance => instance.enabled);
    if (online) {
      toast.error(
        `服务 ${online.serviceName} 的实例 ${online.ip}:${online.port} 仍在线，请先下线后再创建发布申请`
      );
      return;
    }
    setOpen(true);
  };

  return (
    <>
      <Button
        variant="outline"
        className="ns-btn-accent-outline"
        onClick={openRelease}
        disabled={!instances.length}
      >
        <SpugLogo size={16} /> 发布联动
      </Button>
      <SpugReleaseDialog
        open={open}
        envId={envId}
        instances={instances}
        onOpenChange={setOpen}
      />
    </>
  );
}
