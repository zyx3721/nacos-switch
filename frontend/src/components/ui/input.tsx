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
  onReorder,
  viewportClassName,
  emptyText,
  'aria-label': ariaLabel,
}: {
  value?: string | number | null;
  onChange?: (event: { target: { value: string } }) => void;
  children?: React.ReactNode;
  className?: string;
  disabled?: boolean;
  placeholder?: string;
  clearable?: boolean;
  onReorder?: (values: string[]) => void;
  viewportClassName?: string;
  emptyText?: React.ReactNode;
  'aria-label'?: string;
}) {
  const options: SelectOption[] = [];
  collectOptions(children, options);
  const hasEmpty = options.some(option => option.value === EMPTY_VALUE);
  const rawValue = value === undefined || value === null ? '' : String(value);
  const current = rawValue === '' ? (hasEmpty ? EMPTY_VALUE : '') : rawValue;
  const hasValue = current !== '';
  const selectedOption = options.find(
    option => option.value === current && option.value !== EMPTY_VALUE
  );
  const reorderable = Boolean(onReorder);
  const draggingRef = React.useRef<string | null>(null);
  const [draggingValue, setDraggingValue] = React.useState<string | null>(null);
  const [dragOverValue, setDragOverValue] = React.useState<string | null>(null);

  function finishDrag() {
    window.setTimeout(() => {
      draggingRef.current = null;
      setDraggingValue(null);
      setDragOverValue(null);
    }, 0);
  }

  function dropOn(targetValue: string) {
    const sourceValue = draggingRef.current;
    if (!onReorder || !sourceValue || sourceValue === targetValue) {
      finishDrag();
      return;
    }
    const enabledValues = options
      .filter(option => !option.disabled && option.value !== EMPTY_VALUE)
      .map(option => option.value);
    const from = enabledValues.indexOf(sourceValue);
    const to = enabledValues.indexOf(targetValue);
    if (from < 0 || to < 0) {
      finishDrag();
      return;
    }
    enabledValues.splice(from, 1);
    enabledValues.splice(to, 0, sourceValue);
    onReorder(enabledValues);
    finishDrag();
  }

  function clearValue() {
    onChange?.({ target: { value: '' } });
  }

  const trigger = (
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
  );

  return (
    <SelectPrimitive.Root
      value={current}
      onValueChange={next => onChange?.({ target: { value: next === EMPTY_VALUE ? '' : next } })}
      disabled={disabled}
    >
      {selectedOption?.hint ? (
        <AppTooltip label={selectedOption.hint} align="start" className="block w-full">
          {trigger}
        </AppTooltip>
      ) : (
        trigger
      )}
      <SelectPrimitive.Portal>
        <SelectPrimitive.Content className="ns-select-content" position="popper" sideOffset={6}>
          <SelectPrimitive.Viewport className={cn('ns-select-viewport', viewportClassName)}>
            {options.length === 0 && emptyText ? (
              <div className="px-3 py-2 text-xs text-[var(--ns-text-muted)]">{emptyText}</div>
            ) : null}
            {options.map(option => (
              <SelectPrimitive.Item
                key={option.value}
                value={option.value}
                disabled={option.disabled}
                className="ns-select-item"
                draggable={reorderable && !option.disabled}
                data-dragging={draggingValue === option.value ? 'true' : undefined}
                data-drag-over={dragOverValue === option.value ? 'true' : undefined}
                onDragStart={event => {
                  if (!reorderable || option.disabled) {
                    event.preventDefault();
                    return;
                  }
                  draggingRef.current = option.value;
                  setDraggingValue(option.value);
                  event.dataTransfer.effectAllowed = 'move';
                  event.dataTransfer.setData('text/plain', option.value);
                }}
                onDragOver={event => {
                  if (
                    !reorderable ||
                    !draggingRef.current ||
                    option.disabled ||
                    option.value === draggingRef.current
                  ) {
                    return;
                  }
                  event.preventDefault();
                  event.dataTransfer.dropEffect = 'move';
                  setDragOverValue(option.value);
                }}
                onDragLeave={() => {
                  if (dragOverValue === option.value) {
                    setDragOverValue(null);
                  }
                }}
                onDrop={event => {
                  if (!reorderable || option.disabled) {
                    return;
                  }
                  event.preventDefault();
                  dropOn(option.value);
                }}
                onDragEnd={() => {
                  if (reorderable) {
                    finishDrag();
                  }
                }}
                onPointerUp={event => {
                  if (draggingRef.current) {
                    event.preventDefault();
                    event.stopPropagation();
                  }
                }}
                onClick={event => {
                  if (draggingRef.current) {
                    event.preventDefault();
                    event.stopPropagation();
                  }
                }}
              >
                {option.hint ? (
                  <AppTooltip
                    label={option.hint}
                    align="start"
                    className="-ml-3 min-w-0 flex-1 pl-3"
                  >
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
