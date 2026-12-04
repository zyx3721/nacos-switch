import { type ReactNode, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

type TooltipPlacement = 'top' | 'bottom' | 'left' | 'right';
type TooltipAlign = 'start' | 'center' | 'end';

export function AppTooltip({
  label,
  children,
  className,
  placement,
  align = 'center',
  alignText = 'left',
  disabled,
  wrap = false,
  wrapAlign = 'auto',
  maxWidth,
  maxHeight,
}: {
  label?: ReactNode;
  children: ReactNode;
  className?: string;
  placement?: TooltipPlacement;
  align?: TooltipAlign;
  alignText?: 'left' | 'center';
  disabled?: boolean;
  wrap?: boolean;
  wrapAlign?: 'auto' | 'center';
  maxWidth?: number | string;
  maxHeight?: number | string;
}) {
  const triggerRef = useRef<HTMLSpanElement | null>(null);
  const hideTimerRef = useRef<number | null>(null);
  const [tooltip, setTooltip] = useState({
    open: false,
    top: 0,
    left: 0,
    placement: 'top' as TooltipPlacement,
    align,
  });
  const active = !disabled && Boolean(label);

  useEffect(
    () => () => {
      if (hideTimerRef.current !== null) {
        window.clearTimeout(hideTimerRef.current);
      }
    },
    []
  );

  function cancelHide() {
    if (hideTimerRef.current !== null) {
      window.clearTimeout(hideTimerRef.current);
      hideTimerRef.current = null;
    }
  }

  function showTooltip() {
    cancelHide();
    if (!active || !triggerRef.current) return;
    const rect = triggerRef.current.getBoundingClientRect();
    const gap = 8;
    let nextPlacement: TooltipPlacement;
    if (placement) {
      nextPlacement = placement;
    } else if (typeof maxHeight === 'number') {
      const spaceAbove = rect.top;
      const spaceBelow = window.innerHeight - rect.bottom;
      nextPlacement = spaceAbove >= maxHeight + gap || spaceAbove >= spaceBelow ? 'top' : 'bottom';
    } else {
      nextPlacement =
        rect.top < 50 && window.innerHeight - rect.bottom > rect.top ? 'bottom' : 'top';
    }
    const halfWidth = typeof maxWidth === 'number' ? maxWidth / 2 + gap : 0;
    const minCenter = halfWidth || 72;
    const maxCenter = window.innerWidth - (halfWidth || 72);
    const centeredLeft = Math.min(maxCenter, Math.max(minCenter, rect.left + rect.width / 2));
    let resolvedAlign: TooltipAlign = align;
    let left: number;
    if (nextPlacement === 'right') {
      left = rect.right + gap;
    } else if (nextPlacement === 'left') {
      left = rect.left - gap;
    } else if (wrap) {
      if (wrapAlign === 'center') {
        left = centeredLeft;
        resolvedAlign = 'center';
      } else if (rect.left + rect.width / 2 >= window.innerWidth / 2) {
        left = Math.min(rect.right, window.innerWidth - 16);
        resolvedAlign = 'end';
      } else {
        left = Math.max(16, Math.min(rect.left, window.innerWidth - 592));
        resolvedAlign = 'start';
      }
    } else {
      left = align === 'start' ? rect.left : align === 'end' ? rect.right : centeredLeft;
    }
    const top =
      nextPlacement === 'top'
        ? rect.top - gap
        : nextPlacement === 'bottom'
          ? rect.bottom + gap
          : rect.top + rect.height / 2;
    setTooltip({ open: true, top, left, placement: nextPlacement, align: resolvedAlign });
  }

  function hideTooltip() {
    cancelHide();
    hideTimerRef.current = window.setTimeout(() => {
      hideTimerRef.current = null;
      setTooltip(current => ({ ...current, open: false }));
    }, 120);
  }

  const horizontalTransform =
    tooltip.align === 'start' ? '0' : tooltip.align === 'end' ? '-100%' : '-50%';
  const transform =
    tooltip.placement === 'top'
      ? `translate(${horizontalTransform}, -100%)`
      : tooltip.placement === 'bottom'
        ? `translate(${horizontalTransform}, 0)`
        : tooltip.placement === 'right'
          ? 'translate(0, -50%)'
          : 'translate(-100%, -50%)';

  const bubble =
    active && tooltip.open && typeof document !== 'undefined'
      ? createPortal(
          <span
            className="pointer-events-none fixed text-left"
            style={{
              left: tooltip.left,
              top: tooltip.top,
              transform,
              zIndex: 1000,
              maxWidth: 'calc(100vw - 2rem)',
              width: wrap ? 'max-content' : undefined,
            }}
          >
            <span
              className={`ns-tooltip block ${wrap ? 'max-w-xl whitespace-pre-wrap leading-5' : 'whitespace-nowrap'} ${
                alignText === 'center' ? 'text-center' : 'text-left'
              } ${maxHeight ? 'ns-scroll-visible pointer-events-auto overflow-y-auto' : ''}`}
              style={{
                maxWidth,
                maxHeight,
              }}
              onMouseEnter={cancelHide}
              onMouseLeave={hideTooltip}
              onClick={event => event.stopPropagation()}
            >
              {label}
            </span>
          </span>,
          document.body
        )
      : null;

  return (
    <span
      ref={triggerRef}
      className={className}
      onMouseEnter={showTooltip}
      onMouseLeave={hideTooltip}
      onFocus={showTooltip}
      onBlur={hideTooltip}
    >
      {children}
      {bubble}
    </span>
  );
}
