import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Check, ChevronDown } from 'lucide-react';
import { AppTooltip } from '@/components/feedback/app-tooltip';

export type MultiSelectOption = {
  value: number;
  label: string;
  disabled?: boolean;
};

export function MultiSelect({
  options,
  values,
  onChange,
  emptyLabel = '不联动',
  disabled = false,
}: {
  options: MultiSelectOption[];
  values: number[];
  onChange: (values: number[]) => void;
  emptyLabel?: string;
  disabled?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [rect, setRect] = useState<{ left: number; top: number; width: number } | null>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const selected = new Set(values);
  const selectedLabels = options
    .filter(option => selected.has(option.value))
    .map(option => option.label.split(' · ')[0]);
  const summary = selectedLabels.length ? selectedLabels.join('、') : emptyLabel;

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false);
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [open]);

  function openDropdown() {
    if (disabled) return;
    const node = triggerRef.current;
    if (!node) return;
    const box = node.getBoundingClientRect();
    setRect({ left: box.left, top: box.bottom + 6, width: box.width });
    setOpen(true);
  }

  function toggle(value: number) {
    if (disabled) return;
    const next = new Set(selected);
    if (next.has(value)) {
      next.delete(value);
    } else {
      next.add(value);
    }
    onChange(options.map(option => option.value).filter(option => next.has(option)));
  }

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        className="ns-control ns-select-trigger"
        data-state={open ? 'open' : 'closed'}
        aria-haspopup="listbox"
        aria-expanded={open}
        disabled={disabled}
        onClick={() => (open ? setOpen(false) : openDropdown())}
      >
        <span>{summary}</span>
        <ChevronDown className="h-4 w-4 shrink-0" />
      </button>
      {open && rect
        ? createPortal(
            <>
              <div
                className="fixed inset-0 z-[79] pointer-events-auto"
                aria-hidden="true"
                onPointerDown={() => setOpen(false)}
              />
              <div
                className="ns-select-content pointer-events-auto"
                role="listbox"
                aria-multiselectable="true"
                style={{ position: 'fixed', left: rect.left, top: rect.top, width: rect.width }}
              >
                <div className="ns-select-viewport max-h-64 overflow-y-auto">
                  {options.length === 0 ? (
                    <p className="px-3 py-4 text-center text-xs text-[var(--ns-text-muted)]">
                      暂无可选目标
                    </p>
                  ) : (
                    options.map(option => {
                      const checked = selected.has(option.value);
                      return (
                        <label
                          key={option.value}
                          className="ns-select-item gap-2 hover:bg-[var(--ns-accent-soft)]"
                          data-state={checked ? 'checked' : 'unchecked'}
                          data-disabled={option.disabled ? '' : undefined}
                        >
                          <input
                            type="checkbox"
                            className="h-4 w-4 shrink-0 accent-[var(--ns-accent-strong)]"
                            checked={checked}
                            disabled={disabled || option.disabled}
                            onChange={() => toggle(option.value)}
                          />
                          <AppTooltip
                            label={option.label}
                            placement="top"
                            className="block min-w-0 flex-1"
                          >
                            <span className="block truncate">{option.label}</span>
                          </AppTooltip>
                          {checked ? (
                            <span className="ns-select-indicator">
                              <Check className="h-3.5 w-3.5" />
                            </span>
                          ) : null}
                        </label>
                      );
                    })
                  )}
                </div>
                <div className="flex items-center justify-between border-t border-[var(--ns-border)] px-3 py-2 text-xs text-[var(--ns-text-muted)]">
                  <span>{values.length ? `已选择 ${values.length} 个目标` : emptyLabel}</span>
                  {values.length ? (
                    <button
                      type="button"
                      className="text-[var(--ns-accent)] cursor-pointer hover:underline"
                      onClick={() => onChange([])}
                    >
                      清空
                    </button>
                  ) : null}
                </div>
              </div>
            </>,
            document.body
          )
        : null}
    </>
  );
}
