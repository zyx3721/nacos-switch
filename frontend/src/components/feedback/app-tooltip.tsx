import { type ReactNode, type RefObject, useEffect, useRef, useState } from 'react';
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
  anchorRef,
  boundaryRef,
  contentClassName,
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
  anchorRef?: RefObject<HTMLElement | null>;
  boundaryRef?: RefObject<HTMLElement | null>;
  contentClassName?: string;
}) {
  const triggerRef = useRef<HTMLSpanElement | null>(null);
  const hideTimerRef = useRef<number | null>(null);
  const [tooltip, setTooltip] = useState<{
    open: boolean;
    top: number;
    left: number;
    placement: TooltipPlacement;
    align: TooltipAlign;
    maxWidth?: number | string;
  }>({
    open: false,
    top: 0,
    left: 0,
    placement: 'top' as TooltipPlacement,
    align,
    maxWidth,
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
    const anchorRect = anchorRef?.current?.getBoundingClientRect();
    const boundaryRight = boundaryRef?.current?.getBoundingClientRect().right;
    let resolvedMaxWidth = maxWidth;
    if (anchorRect && boundaryRight !== undefined) {
      const available = Math.floor(boundaryRight - Math.max(16, anchorRect.left) - 12);
      if (available > 0) {
        resolvedMaxWidth = available;
      }
    }
    const halfWidth = typeof resolvedMaxWidth === 'number' ? resolvedMaxWidth / 2 + gap : 0;
    const minCenter = halfWidth || 72;
    const maxCenter = window.innerWidth - (halfWidth || 72);
    const centeredLeft = Math.min(maxCenter, Math.max(minCenter, rect.left + rect.width / 2));
    let resolvedAlign: TooltipAlign = align;
    let left: number;
    if (anchorRect) {
      left = Math.max(16, anchorRect.left);
      resolvedAlign = 'start';
    } else if (nextPlacement === 'right') {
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
    setTooltip({
      open: true,
      top,
      left,
      placement: nextPlacement,
      align: resolvedAlign,
      maxWidth: resolvedMaxWidth,
    });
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

  const contentClasses =
    contentClassName ??
    (wrap ? 'max-w-xl whitespace-pre-wrap break-words leading-5' : 'whitespace-nowrap');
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
              maxWidth: tooltip.maxWidth ?? 'calc(100vw - 2rem)',
              width: wrap ? 'max-content' : undefined,
            }}
          >
            <span
              className={`ns-tooltip block ${contentClasses} ${
                alignText === 'center' ? 'text-center' : 'text-left'
              } ${maxHeight ? 'ns-scroll-visible pointer-events-auto overflow-y-auto' : ''}`}
              style={{
                maxWidth: tooltip.maxWidth,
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
