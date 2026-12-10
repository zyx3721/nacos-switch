import { RefreshCcw, RotateCcw } from 'lucide-react';
import type { NginxChange, NginxTarget } from '@/lib/api';
import { formatTime } from '@/lib/utils';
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

export function NginxChangesDialog({
  target,
  changes,
  backupFile,
  onBackupFileChange,
  onClose,
  onTest,
  onReload,
  onRefresh,
  onRestore,
  onRestoreBackup,
}: {
  target: NginxTarget | null;
  changes: NginxChange[];
  backupFile: string;
  onBackupFileChange: (value: string) => void;
  onClose: () => void;
  onTest: () => void;
  onReload: () => void;
  onRefresh: () => void;
  onRestore: (address: string) => void;
  onRestoreBackup: (backupFile: string) => void;
}) {
  return (
    <Dialog open={target !== null} onOpenChange={open => !open && onClose()}>
      <DialogContent wide>
        <DialogHeader>
          <DialogTitle>nginx 变更 · {target?.name}</DialogTitle>
          <DialogDescription>按地址恢复注释，或从备份文件整体恢复</DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-4">
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="ghost"
              size="sm"
              className="ns-row-action ns-row-action-edit ns-row-action-text"
              onClick={onTest}
            >
              校验文件
            </Button>
            <Button
              variant="ghost"
              size="sm"
              className="ns-row-action ns-row-action-success ns-row-action-text"
              onClick={onReload}
            >
              重新加载
            </Button>
            <Button
              variant="ghost"
              size="sm"
              className="ns-row-action ns-row-action-warning ns-row-action-text ml-auto"
              onClick={onRefresh}
            >
              <RefreshCcw /> 刷新
            </Button>
          </div>
          <div className="overflow-hidden rounded-lg border border-[var(--ns-border)]">
            <div className="bg-[var(--ns-table-head-bg)] pr-2.5">
              <table className="ns-data-table w-full table-fixed text-center text-sm">
                <colgroup>
                  <col className="w-[28%]" />
                  <col className="w-[16%]" />
                  <col className="w-[14%]" />
                  <col className="w-[24%]" />
                  <col className="w-[18%]" />
                </colgroup>
                <thead className="text-center text-xs font-semibold text-[var(--ns-text-muted)]">
                  <tr>
                    <th className="px-4 py-3 font-semibold">地址</th>
                    <th className="px-4 py-3 font-semibold">类型</th>
                    <th className="px-4 py-3 font-semibold">行号</th>
                    <th className="px-4 py-3 font-semibold">时间</th>
                    <th className="px-4 py-3 font-semibold">操作</th>
                  </tr>
                </thead>
              </table>
            </div>
            <div className="ns-scroll-visible max-h-60 overflow-y-auto [scrollbar-gutter:stable]">
              <table className="ns-data-table w-full table-fixed text-center text-sm">
                <colgroup>
                  <col className="w-[28%]" />
                  <col className="w-[16%]" />
                  <col className="w-[14%]" />
                  <col className="w-[24%]" />
                  <col className="w-[18%]" />
                </colgroup>
                <tbody className="divide-y divide-[var(--ns-border)]">
                  {changes.map(change => (
                    <tr key={change.id} className="ns-table-row-hover">
                      <td className="mono px-4 py-3 text-sm text-[var(--ns-text)]">
                        <span className="mx-auto block max-w-full truncate">{change.address}</span>
                      </td>
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">{change.kind}</td>
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        {change.lineStart}-{change.lineEnd}
                      </td>
                      <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                        {formatTime(change.createdAt)}
                      </td>
                      <td className="px-4 py-3">
                        {change.state === 'disabled' ? (
                          <Button
                            variant="ghost"
                            size="sm"
                            className="ns-row-action ns-row-action-edit ns-row-action-text"
                            onClick={() => onRestore(change.address)}
                          >
                            <RotateCcw /> 恢复
                          </Button>
                        ) : (
                          <Badge tone="green">已恢复</Badge>
                        )}
                      </td>
                    </tr>
                  ))}
                  {changes.length === 0 ? (
                    <tr>
                      <td
                        colSpan={5}
                        className="px-4 py-6 text-center text-sm text-[var(--ns-text-muted)]"
                      >
                        没有未恢复的注释
                      </td>
                    </tr>
                  ) : null}
                </tbody>
              </table>
            </div>
          </div>
          <div className="rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)] p-3">
            <p className="mb-2 text-sm font-medium text-[var(--ns-text)]">从备份恢复</p>
            <div className="flex gap-2">
              <Input
                value={backupFile}
                onChange={event => onBackupFileChange(event.target.value)}
                placeholder="/path/site.conf.nacos-switch.bak.20260101-120000.000000000"
              />
              <Button
                variant="danger"
                onClick={() => backupFile.trim() && onRestoreBackup(backupFile.trim())}
                disabled={!backupFile.trim()}
              >
                恢复备份
              </Button>
            </div>
          </div>
        </DialogBody>
        <DialogFooter>
          <Button onClick={onClose}>关闭</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}