import { useId } from 'react';

export function SpugLogo({ size = 18, className }: { size?: number; className?: string }) {
  const maskId = `spug-logo-${useId().replace(/:/g, '')}`;
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      className={className}
      aria-hidden="true"
      focusable="false"
    >
      <defs>
        <mask id={maskId}>
          <rect width="24" height="24" fill="white" />
          <circle cx="4.8" cy="16.7" r="0.85" fill="black" />
          <circle cx="8.8" cy="11.7" r="0.85" fill="black" />
          <circle cx="17.2" cy="6.7" r="0.85" fill="black" />
          <rect x="8.6" y="16.2" width="2.4" height="0.7" rx="0.35" fill="black" />
          <rect x="12.6" y="11.2" width="2.4" height="0.7" rx="0.35" fill="black" />
        </mask>
      </defs>
      <g transform="rotate(-18 12 12)">
        <g fill="currentColor" mask={`url(#${maskId})`}>
          <rect x="1.6" y="14.6" width="13.4" height="4.2" rx="2.1" />
          <rect x="5.6" y="9.6" width="12.8" height="4.2" rx="2.1" />
          <rect x="15" y="4.6" width="6.8" height="4.2" rx="2.1" />
        </g>
      </g>
    </svg>
  );
}
