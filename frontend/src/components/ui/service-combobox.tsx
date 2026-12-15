import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { ChevronDown } from 'lucide-react';
import { cn } from '@/lib/utils';
import { Input } from '@/components/ui/input';

type Position = {
  left: number;
  top: number;
  width: number;
};

export function ServiceCombobox({
  value,
  onChange,
  options,
  placeholder,
  disabled = false,
  ariaLabel,
}: {
  value: string;
  onChange: (value: string) => void;
  options: string[];
  placeholder?: string;
  disabled?: boolean;
  ariaLabel?: string;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState(value);
  const [active, setActive] = useState(0);
  const [position, setPosition] = useState<Position | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const dropdownRef = useRef<HTMLDivElement>(null);
  const stepperRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) setQuery(value);
  }, [open, value]);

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
        stepperRef.current?.contains(target)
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

  const keyword = query.trim().toLowerCase();
  const filtered = options
    .filter(option => option.toLowerCase().includes(keyword))
    .slice(0, 100);

  const choose = (option: string) => {
    onChange(option);
    setQuery(option);
    setOpen(false);
  };

  const toggle = () => {
    if (disabled) return;
    if (open) {
      setOpen(false);
      return;
    }
    setOpen(true);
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
        className="ns-input-stepper"
        onChange={event => {
          const next = event.target.value;
          setQuery(next);
          onChange(next);
          setOpen(true);
          setActive(0);
        }}
        onFocus={() => setOpen(true)}
        onKeyDown={event => {
          if (event.key === 'ArrowDown') {
            event.preventDefault();
            setOpen(true);
            setActive(previous => Math.min(filtered.length - 1, previous + 1));
            return;
          }
          if (event.key === 'ArrowUp') {
            event.preventDefault();
            setActive(previous => Math.max(0, previous - 1));
            return;
          }
          if (event.key === 'Enter' && open && filtered[active]) {
            event.preventDefault();
            choose(filtered[active]);
            return;
          }
          if (event.key === 'Escape') {
            setOpen(false);
          }
        }}
      />
      <button
        ref={stepperRef}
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
              {filtered.length === 0 ? (
                <p className="px-3 py-2 text-xs text-[var(--ns-text-muted)]">没有匹配的服务名</p>
              ) : (
                filtered.map((option, index) => (
                  <button
                    key={option}
                    type="button"
                    className={cn(
                      'flex h-9 w-full cursor-pointer items-center rounded-md px-3 text-left text-sm text-[var(--ns-text)]',
                      index === active ? 'bg-teal-500/10' : 'hover:bg-[var(--ns-surface-soft)]'
                    )}
                    onMouseEnter={() => setActive(index)}
                    onPointerDown={event => event.preventDefault()}
                    onClick={() => choose(option)}
                  >
                    {option}
                  </button>
                ))
              )}
            </div>,
            document.body
          )
        : null}
    </div>
  );
}
