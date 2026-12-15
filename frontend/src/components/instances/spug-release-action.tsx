import { useState } from 'react';
import type { Instance } from '@/lib/api';
import { SpugLogo } from '@/components/SpugLogo';
import { Button } from '@/components/ui/button';
import { SpugReleaseDialog } from '@/components/dialogs/spug-release-dialog';

export function SpugReleaseAction({
  envId,
  instances,
  enabled,
}: {
  envId: number;
  instances: Instance[];
  enabled: boolean;
}) {
  const [open, setOpen] = useState(false);
  if (!enabled) return null;
  return (
    <>
      <Button
        variant="outline"
        className="ns-btn-accent-outline"
        onClick={() => setOpen(true)}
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
