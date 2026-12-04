import * as React from 'react';
import * as SelectPrimitive from '@radix-ui/react-select';
import { Check, ChevronDown, X } from 'lucide-react';
import { cn } from '@/lib/utils';
import { AppTooltip } from '@/components/feedback/app-tooltip';

export const Input = React.forwardRef<HTMLInputElement, React.ComponentProps<'input'>>(
  ({ className, ...props }, ref) => (
    <input ref={ref} className={cn('ns-control', className)} {...props} />
  )
);
Input.displayName = 'Input';

export const Textarea = React.forwardRef<HTMLTextAreaElement, React.ComponentProps<'textarea'>>(
  ({ className, ...props }, ref) => (
    <textarea ref={ref} className={cn('ns-control', className)} {...props} />
  )
);
Textarea.displayName = 'Textarea';

const EMPTY_VALUE = '__ns_empty__';

type SelectOption = {
  value: string;
  label: React.ReactNode;
  hint?: string;
  disabled: boolean;
};

function collectOptions(children: React.ReactNode, result: SelectOption[]) {
  React.Children.forEach(children, child => {
    if (!React.isValidElement(child)) return;
    if (child.type === React.Fragment) {
      const props = child.props as { children?: React.ReactNode };
      collectOptions(props.children, result);
      return;
    }
    if (child.type !== 'option') return;
    const props = child.props as {
      value?: string | number;
      disabled?: boolean;
      title?: string;
      children?: React.ReactNode;
    };
    const raw = props.value === undefined ? '' : String(props.value);
    result.push({
      value: raw === '' ? EMPTY_VALUE : raw,
      label: props.children,
      hint: props.title,
      disabled: Boolean(props.disabled),
    });
  });
}

export function Select({
  value,
  onChange,
  children,
  className,
  disabled = false,
  placeholder = '请选择',
  clearable = false,
  'aria-label': ariaLabel,
}: {
  value?: string | number | null;
  onChange?: (event: { target: { value: string } }) => void;
  children?: React.ReactNode;
  className?: string;
  disabled?: boolean;
  placeholder?: string;
  clearable?: boolean;
  'aria-label'?: string;
}) {
  const options: SelectOption[] = [];
  collectOptions(children, options);
  const hasEmpty = options.some(option => option.value === EMPTY_VALUE);
  const rawValue = value === undefined || value === null ? '' : String(value);
  const current = rawValue === '' ? (hasEmpty ? EMPTY_VALUE : '') : rawValue;
  const hasValue = current !== '';

  function clearValue() {
    onChange?.({ target: { value: '' } });
  }

  return (
    <SelectPrimitive.Root
      value={current}
      onValueChange={next => onChange?.({ target: { value: next === EMPTY_VALUE ? '' : next } })}
      disabled={disabled}
    >
      <SelectPrimitive.Trigger
        className={cn('ns-control ns-select-trigger', className)}
        aria-label={ariaLabel}
      >
        <SelectPrimitive.Value placeholder={placeholder} />
        {clearable && hasValue ? (
          <span
            role="button"
            tabIndex={-1}
            aria-label="清除选择"
            data-clear="true"
            className="ns-select-clear"
            onPointerDown={event => {
              event.preventDefault();
              event.stopPropagation();
            }}
            onClick={event => {
              event.preventDefault();
              event.stopPropagation();
              clearValue();
            }}
            onKeyDown={event => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                event.stopPropagation();
                clearValue();
              }
            }}
          >
            <X className="h-3.5 w-3.5" />
          </span>
        ) : (
          <ChevronDown className="h-4 w-4 shrink-0" />
        )}
      </SelectPrimitive.Trigger>
      <SelectPrimitive.Portal>
        <SelectPrimitive.Content className="ns-select-content" position="popper" sideOffset={6}>
          <SelectPrimitive.Viewport className="ns-select-viewport">
            {options.map(option => (
              <SelectPrimitive.Item
                key={option.value}
                value={option.value}
                disabled={option.disabled}
                className="ns-select-item"
              >
                {option.hint ? (
                  <AppTooltip label={option.hint} placement="right" className="min-w-0 flex-1">
                    <SelectPrimitive.ItemText>{option.label}</SelectPrimitive.ItemText>
                  </AppTooltip>
                ) : (
                  <SelectPrimitive.ItemText>{option.label}</SelectPrimitive.ItemText>
                )}
                <SelectPrimitive.ItemIndicator className="ns-select-indicator">
                  <Check className="h-3.5 w-3.5" />
                </SelectPrimitive.ItemIndicator>
              </SelectPrimitive.Item>
            ))}
          </SelectPrimitive.Viewport>
        </SelectPrimitive.Content>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  );
}

export function Field({
  label,
  hint,
  required = false,
  children,
  className,
}: {
  label: string;
  hint?: string;
  required?: boolean;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <label className={cn('flex flex-col gap-1.5 text-sm', className)}>
      <span className="font-medium text-[var(--ns-text)]">
        {required ? <span className="mr-1 text-red-400">*</span> : null}
        {label}
      </span>
      {children}
      {hint ? <span className="text-xs text-[var(--ns-text-muted)]">{hint}</span> : null}
    </label>
  );
}
