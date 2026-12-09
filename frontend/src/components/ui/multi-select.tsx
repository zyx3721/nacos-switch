import type { ReactNode } from 'react';

export type MultiSelectOption = {
  value: number;
  label: ReactNode;
  hint?: string;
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
  const selected = new Set(values);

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
    <div className="space-y-2">
      <div className="max-h-44 overflow-y-auto rounded-lg border border-[var(--ns-border)] bg-[var(--ns-control-bg)]">
        {options.length === 0 ? (
          <p className="px-3 py-4 text-center text-xs text-[var(--ns-text-muted)]">暂无可选目标</p>
        ) : (
          options.map(option => {
            const checked = selected.has(option.value);
            return (
              <label
                key={option.value}
                className={`flex cursor-pointer items-start gap-2.5 border-b border-[var(--ns-border)] px-3 py-2.5 last:border-b-0 ${
                  checked ? 'bg-[var(--ns-accent-soft)]' : 'hover:bg-[var(--ns-accent-soft)]'
                } ${disabled || option.disabled ? 'cursor-not-allowed opacity-60' : ''}`}
              >
                <input
                  type="checkbox"
                  className="mt-0.5 h-4 w-4 shrink-0 accent-[var(--ns-accent-strong)]"
                  checked={checked}
                  disabled={disabled || option.disabled}
                  onChange={() => toggle(option.value)}
                />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm text-[var(--ns-text)]">
                    {option.label}
                  </span>
                  {option.hint ? (
                    <span className="mt-0.5 block truncate text-xs text-[var(--ns-text-muted)]">
                      {option.hint}
                    </span>
                  ) : null}
                </span>
              </label>
            );
          })
        )}
      </div>
      <p className="text-xs text-[var(--ns-text-muted)]">
        {values.length > 0 ? `已选择 ${values.length} 个目标` : emptyLabel}
      </p>
    </div>
  );
}
