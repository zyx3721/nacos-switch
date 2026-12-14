import { useEffect, useMemo, useState } from 'react';
import { Check, Download, FileDown } from 'lucide-react';
import { toast } from 'sonner';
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
import { Field, Input, Select } from '@/components/ui/input';
import { cn } from '@/lib/utils';
import {
  exportRows,
  localTimestamp,
  sanitizeExportFileName,
  type ExportColumn,
  type ExportFormat,
} from '@/lib/export-data';

const formats: Array<{ value: ExportFormat; label: string }> = [
  { value: 'xlsx', label: 'XLSX' },
  { value: 'xls', label: 'XLS' },
  { value: 'csv', label: 'CSV' },
  { value: 'txt', label: 'TXT' },
];

export function ExportDialog<T>({
  open,
  onOpenChange,
  title,
  description,
  filenamePrefix,
  items,
  columns,
  successText,
  onExported,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: string;
  filenamePrefix: string;
  items: T[];
  columns: ExportColumn<T>[];
  successText: string;
  onExported?: (count: number) => void | Promise<void>;
}) {
  const [format, setFormat] = useState<ExportFormat>('xlsx');
  const [filename, setFilename] = useState(`${filenamePrefix}-${localTimestamp()}`);
  const [selectedColumnIds, setSelectedColumnIds] = useState<string[]>(() =>
    columns.map(column => column.id ?? column.header)
  );

  useEffect(() => {
    if (!open) return;
    setFormat('xlsx');
    setFilename(`${filenamePrefix}-${localTimestamp()}`);
    setSelectedColumnIds(columns.map(column => column.id ?? column.header));
  }, [columns, filenamePrefix, open]);

  const selectedColumns = useMemo(
    () => columns.filter(column => selectedColumnIds.includes(column.id ?? column.header)),
    [columns, selectedColumnIds]
  );
  const previewName = `${sanitizeExportFileName(filename || `${filenamePrefix}-${localTimestamp()}`)}.${format}`;
  const allSelected = selectedColumns.length === columns.length;

  async function handleExport() {
    if (selectedColumns.length === 0) {
      toast.warning('请选择至少一个导出字段');
      return;
    }
    exportRows(items, selectedColumns, format, filename);
    try {
      await onExported?.(items.length);
    } catch (error) {
      toast.error((error as Error).message);
    }
    toast.success(successText);
    onOpenChange(false);
  }

  function toggleAllColumns() {
    setSelectedColumnIds(allSelected ? [] : columns.map(column => column.id ?? column.header));
  }

  function toggleColumn(id: string) {
    setSelectedColumnIds(current =>
      current.includes(id) ? current.filter(item => item !== id) : [...current, id]
    );
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="max-h-[88vh] gap-0 overflow-hidden p-0 sm:max-w-[680px]"
        onOpenAutoFocus={event => event.preventDefault()}
      >
        <DialogHeader>
          <DialogTitle>导出{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-5">
          <div className="grid gap-4 md:grid-cols-[1fr_180px]">
            <Field label="导出名称">
              <Input
                value={filename}
                onChange={event => setFilename(event.target.value)}
                aria-label="导出名称"
              />
            </Field>
            <Field label="扩展名">
              <Select
                value={format}
                onChange={event => setFormat(event.target.value as ExportFormat)}
                aria-label="导出格式"
              >
                {formats.map(item => (
                  <option key={item.value} value={item.value}>
                    {item.label}
                  </option>
                ))}
              </Select>
            </Field>
          </div>
          <div className="space-y-3 rounded-xl border border-[var(--ns-border)] bg-[var(--ns-control-bg)]/60 p-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <p className="text-xs font-semibold text-[var(--ns-text)]">导出字段</p>
                <p className="mt-1 text-xs text-[var(--ns-text-muted)]">
                  默认导出全部字段，可按需取消
                </p>
              </div>
              <Button variant="outline" size="sm" onClick={toggleAllColumns}>
                {allSelected ? '取消全选' : '全选'}
              </Button>
            </div>
            <div className="grid grid-cols-2 gap-2 md:grid-cols-3">
              {columns.map(column => {
                const id = column.id ?? column.header;
                const selected = selectedColumnIds.includes(id);
                return (
                  <button
                    key={id}
                    type="button"
                    onClick={() => toggleColumn(id)}
                    className={cn(
                      'group flex h-10 min-w-0 cursor-pointer items-center gap-2 rounded-lg border px-3 text-left text-sm transition',
                      selected
                        ? 'border-[rgba(45,212,191,0.4)] bg-[rgba(45,212,191,0.1)] text-[var(--ns-text)]'
                        : 'border-[var(--ns-border)] bg-[var(--ns-control-bg)] text-[var(--ns-text-muted)]',
                      'hover:-translate-y-px hover:border-[rgba(59,130,246,0.45)] hover:bg-[rgba(59,130,246,0.12)] hover:text-[var(--ns-accent-hover)] hover:shadow-[0_10px_24px_rgba(37,99,235,0.16)]'
                    )}
                  >
                    <span
                      className={cn(
                        'flex h-4 w-4 shrink-0 items-center justify-center rounded border transition',
                        selected
                          ? 'border-[rgba(45,212,191,0.7)] bg-[rgba(45,212,191,0.2)]'
                          : 'border-[var(--ns-border)]',
                        'group-hover:border-[rgba(59,130,246,0.6)] group-hover:bg-[rgba(59,130,246,0.12)]'
                      )}
                    >
                      {selected ? <Check className="h-3 w-3" /> : null}
                    </span>
                    <span className="min-w-0 truncate">{column.header}</span>
                  </button>
                );
              })}
            </div>
          </div>
          <div className="flex items-center gap-3 rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)] px-3 py-3 text-sm text-[var(--ns-text-muted)]">
            <FileDown className="h-4 w-4 shrink-0" />
            <span className="min-w-0 flex-1 truncate">{previewName}</span>
            <span className="shrink-0 text-xs">
              {selectedColumns.length}/{columns.length} 列
            </span>
          </div>
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={handleExport}>
            <Download /> 导出
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
