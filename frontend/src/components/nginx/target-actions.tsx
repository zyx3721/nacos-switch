import {
  CheckCircle2,
  Copy,
  FileSearch,
  Pencil,
  RefreshCcw,
  Trash2,
  Wrench,
  XCircle,
} from 'lucide-react';
import type { NginxTarget } from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Spinner } from '@/components/ui/primitives';
import { AppTooltip } from '@/components/feedback/app-tooltip';

export function NginxTargetActions({
  target,
  scanning,
  toggling,
  onEdit,
  onCopy,
  onProbe,
  onScan,
  onChanges,
  onToggle,
  onDelete,
}: {
  target: NginxTarget;
  scanning: boolean;
  toggling: boolean;
  onEdit: () => void;
  onCopy: () => void;
  onProbe: () => void;
  onScan: () => void;
  onChanges: () => void;
  onToggle: () => void;
  onDelete: () => void;
}) {
  return (
    <div className="flex items-center justify-center gap-1.5">
      <AppTooltip label="编辑">
        <Button
          variant="ghost"
          size="sm"
          aria-label="编辑 nginx 目标"
          className="ns-row-action ns-row-action-edit"
          onClick={onEdit}
        >
          <Pencil />
        </Button>
      </AppTooltip>
      <AppTooltip label="复制">
        <Button
          variant="ghost"
          size="sm"
          aria-label="复制 nginx 目标"
          className="ns-row-action ns-row-action-copy"
          onClick={onCopy}
        >
          <Copy />
        </Button>
      </AppTooltip>
      <AppTooltip label="探测">
        <Button
          variant="ghost"
          size="sm"
          aria-label="探测"
          className="ns-row-action ns-row-action-test"
          onClick={onProbe}
        >
          <Wrench />
        </Button>
      </AppTooltip>
      <AppTooltip label="解析">
        <Button
          variant="ghost"
          size="sm"
          aria-label="解析"
          className="ns-row-action ns-row-action-copy"
          onClick={onScan}
          disabled={scanning}
        >
          {scanning ? <Spinner /> : <FileSearch />}
        </Button>
      </AppTooltip>
      <AppTooltip label="变更">
        <Button
          variant="ghost"
          size="sm"
          aria-label="变更"
          className="ns-row-action ns-row-action-warning"
          onClick={onChanges}
        >
          <RefreshCcw />
        </Button>
      </AppTooltip>
      <AppTooltip label={target.enabled ? '已启用（点击停用）' : '已停用（点击启用）'}>
        <Button
          variant="ghost"
          size="sm"
          aria-label={target.enabled ? '停用 nginx 目标' : '启用 nginx 目标'}
          className={`ns-row-action ${
            target.enabled ? 'ns-row-action-success' : 'ns-row-action-warning'
          }`}
          onClick={onToggle}
          disabled={toggling}
        >
          {target.enabled ? <CheckCircle2 /> : <XCircle />}
        </Button>
      </AppTooltip>
      <AppTooltip label="删除">
        <Button
          variant="ghost"
          size="sm"
          aria-label="删除 nginx 目标"
          className="ns-row-action ns-row-action-delete"
          onClick={onDelete}
        >
          <Trash2 />
        </Button>
      </AppTooltip>
    </div>
  );
}