import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { ChevronDown } from 'lucide-react';
import { cn } from '@/lib/utils';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { Input } from '@/components/ui/input';

export type ComboboxOption = {
  value: string;
  label: string;
  hint?: string;
  tooltip?: string;
};

type Position = {
  left: number;
  top: number;
  width: number;
};

export function OptionCombobox({
  value,
  options,
  onChange,
  placeholder,
  ariaLabel,
  allowCustom = false,
  emptyText = '没有匹配项',
  disabled = false,
}: {
  value: string;
  options: ComboboxOption[];
  onChange: (value: string) => void;
  placeholder?: string;
  ariaLabel?: string;
  allowCustom?: boolean;
  emptyText?: string;
  disabled?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [keyword, setKeyword] = useState('');
  const [active, setActive] = useState(0);
  const [position, setPosition] = useState<Position | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const dropdownRef = useRef<HTMLDivElement>(null);
  const toggleRef = useRef<HTMLButtonElement>(null);

  const selected = options.find(option => option.value === value);
  const display = selected?.label ?? (allowCustom ? value : '');
  const selectedHint = selected?.hint;
  const showHint = Boolean(selectedHint && query === display);

  useEffect(() => {
    if (!open) {
      setQuery(display);
      setKeyword('');
    }
  }, [display, open]);

  useEffect(() => {
    if (!open) return;
    const updatePosition = () => {
      const rect = inputRef.current?.getBoundingClientRect();
      if (!rect) return;
      const dropdownHeight = 208;
      const top =
        window.innerHeight - rect.bottom >= dropdownHeight || rect.top < dropdownHeight
          ? rect.bottom + 6
          : rect.top - dropdownHeight - 6;
      setPosition({ left: rect.left, top, width: rect.width });
    };
    updatePosition();
    window.addEventListener('resize', updatePosition);
    window.addEventListener('scroll', updatePosition, true);
    return () => {
      window.removeEventListener('resize', updatePosition);
      window.removeEventListener('scroll', updatePosition, true);
    };
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const handleOutside = (event: PointerEvent) => {
      const target = event.target as Node;
      if (
        inputRef.current?.contains(target) ||
        dropdownRef.current?.contains(target) ||
        toggleRef.current?.contains(target)
      ) {
        return;
      }
      setOpen(false);
    };
    document.addEventListener('pointerdown', handleOutside, true);
    return () => document.removeEventListener('pointerdown', handleOutside, true);
  }, [open]);

  useEffect(() => {
    const element = dropdownRef.current;
    if (!open || !element) return;
    const handleWheel = (event: WheelEvent) => {
      event.preventDefault();
      event.stopPropagation();
      element.scrollTop += event.deltaY;
    };
    element.addEventListener('wheel', handleWheel, { passive: false });
    return () => element.removeEventListener('wheel', handleWheel);
  }, [open, position]);

  const normalized = keyword.trim().toLowerCase();
  const filtered = options.filter(option => option.label.toLowerCase().includes(normalized));
  const visible = filtered.slice(0, 100);
  const truncated = filtered.length > visible.length;

  const choose = (option: ComboboxOption) => {
    onChange(option.value);
    setQuery(option.label);
    setKeyword('');
    setOpen(false);
  };

  const openList = () => {
    if (disabled) return;
    setQuery(display);
    setActive(Math.max(0, options.findIndex(option => option.value === value)));
    setOpen(true);
  };

  const toggle = () => {
    if (disabled) return;
    if (open) {
      setOpen(false);
      return;
    }
    openList();
  };

  return (
    <div className="relative">
      <Input
        ref={inputRef}
        role="combobox"
        aria-label={ariaLabel}
        aria-expanded={open}
        value={query}
        disabled={disabled}
        placeholder={placeholder}
        className={cn('ns-input-stepper', showHint && 'ns-input-stepper-hint text-ellipsis')}
        onFocus={openList}
        onClick={() => {
          if (!open) openList();
        }}
        onChange={event => {
          const next = event.target.value;
          setQuery(next);
          setKeyword(next);
          setOpen(true);
          setActive(0);
          if (allowCustom) onChange(next);
        }}
        onKeyDown={event => {
          if (event.key === 'ArrowDown') {
            event.preventDefault();
            setOpen(true);
            setActive(previous => Math.min(visible.length - 1, previous + 1));
            return;
          }
          if (event.key === 'ArrowUp') {
            event.preventDefault();
            setActive(previous => Math.max(0, previous - 1));
            return;
          }
          if (event.key === 'Enter' && open && visible[active]) {
            event.preventDefault();
            choose(visible[active]);
            return;
          }
          if (event.key === 'Escape') {
            setOpen(false);
          }
        }}
        onBlur={() => {
          if (!allowCustom) setQuery(display);
        }}
      />
      {showHint ? (
        <span className="pointer-events-none absolute right-10 top-1/2 w-28 -translate-y-1/2 truncate text-right text-xs tabular-nums text-[var(--ns-text-muted)]">
          {selectedHint}
        </span>
      ) : null}
      <button
        ref={toggleRef}
        type="button"
        tabIndex={-1}
        aria-label={open ? '收起选项' : '展开选项'}
        className="absolute right-2 top-1/2 flex h-6 w-6 -translate-y-1/2 cursor-pointer items-center justify-center text-[var(--ns-text-muted)] transition hover:text-[var(--ns-accent)]"
        onPointerDown={event => event.preventDefault()}
        onClick={toggle}
      >
        <ChevronDown
          className={cn('h-4 w-4 transition-transform', open && 'rotate-180')}
        />
      </button>
      {open && !disabled && position
        ? createPortal(
            <div
              ref={dropdownRef}
              className="ns-scroll-visible pointer-events-auto fixed z-[1000] max-h-52 cursor-pointer overflow-y-auto overscroll-contain rounded-lg border p-1"
              style={{
                left: position.left,
                top: position.top,
                width: position.width,
                borderColor: 'var(--ns-popover-border)',
                background: 'var(--ns-popover-bg)',
                boxShadow: '0 14px 34px rgba(15, 23, 42, 0.13)',
              }}
            >
              {visible.length === 0 ? (
                <p className="px-3 py-2 text-xs text-[var(--ns-text-muted)]">{emptyText}</p>
              ) : (
                visible.map((option, index) => (
                  <button
                    key={option.value}
                    type="button"
                    className={cn(
                      'flex h-9 w-full cursor-pointer items-center rounded-md px-3 text-left text-sm text-[var(--ns-text)]',
                      index === active ? 'bg-teal-500/10' : 'hover:bg-[var(--ns-surface-soft)]'
                    )}
                    onMouseEnter={() => setActive(index)}
                    onPointerDown={event => event.preventDefault()}
                    onClick={() => choose(option)}
                  >
                    <AppTooltip
                      label={option.tooltip ?? option.label}
                      wrap
                      align="start"
                      anchorRef={dropdownRef}
                      maxWidth={Math.max(160, window.innerWidth - position.left - 16)}
                      contentClassName="whitespace-pre-wrap leading-5"
                      className="min-w-0 flex-1"
                    >
                      <span className="block truncate text-left">{option.label}</span>
                    </AppTooltip>
                    {option.hint ? (
                      <span className="ml-3 shrink-0 text-xs text-[var(--ns-text-muted)]">
                        {option.hint}
                      </span>
                    ) : null}
                  </button>
                ))
              )}
              {truncated ? (
                <p className="px-3 py-2 text-xs text-[var(--ns-text-muted)]">
                  仅显示前 100 项，请输入关键字筛选
                </p>
              ) : null}
            </div>,
            document.body
          )
        : null}
    </div>
  );
}
