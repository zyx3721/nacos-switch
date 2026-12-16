import { useEffect, useState } from 'react';

const storageKey = 'ns.instancesAutoRefresh';

export const instanceAutoRefreshMs = 30000;

export function useInstanceAutoRefresh() {
  const [enabled, setEnabled] = useState(true);

  useEffect(() => {
    if (window.localStorage.getItem(storageKey) === '0') {
      setEnabled(false);
    }
  }, []);

  const toggle = (next: boolean) => {
    setEnabled(next);
    window.localStorage.setItem(storageKey, next ? '1' : '0');
  };

  return { enabled, toggle };
}

export function formatRefreshTime(timestamp: number): string {
  if (!timestamp) return '';
  return new Date(timestamp).toLocaleTimeString('zh-CN', { hour12: false });
}
