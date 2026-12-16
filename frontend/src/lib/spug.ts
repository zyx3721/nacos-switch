export type SpugBadgeTone = 'green' | 'red' | 'yellow' | 'blue' | 'purple' | 'slate';

export function monitorStatusLabel(status: string): string {
  switch (status) {
    case 'monitoring':
      return '监控中';
    case 'success':
      return '成功';
    case 'failed':
      return '失败';
    case 'unknown':
      return '结果未知';
    default:
      return status;
  }
}

export function monitorTone(status: string): SpugBadgeTone {
  if (status === 'success') return 'green';
  if (status === 'failed') return 'red';
  if (status === 'unknown') return 'yellow';
  if (status === 'monitoring') return 'blue';
  return 'slate';
}

export function isReleaseMonitorActive(item: {
  releaseStatus: string;
  restoreStatus: string;
}): boolean {
  return (
    item.releaseStatus === 'monitoring' ||
    (item.releaseStatus === 'success' && item.restoreStatus === 'waiting_online')
  );
}

export function restoreStatusLabel(status: string): string {
  switch (status) {
    case 'pending':
      return '待恢复';
    case 'waiting_online':
      return '等待上线';
    case 'restored':
      return '已恢复';
    case 'failed':
      return '恢复失败';
    case 'online_timeout':
      return '上线超时';
    case 'skipped':
      return '保持注释';
    default:
      return status;
  }
}

export function restoreTone(status: string): SpugBadgeTone {
  if (status === 'restored') return 'green';
  if (status === 'failed') return 'red';
  if (status === 'pending' || status === 'waiting_online') return 'blue';
  if (status === 'online_timeout') return 'yellow';
  return 'slate';
}

export function spugRequestTone(status: string): SpugBadgeTone {
  if (status === '3' || status === '4') return 'green';
  if (status === '-3' || status === '-1') return 'red';
  if (status === '2') return 'blue';
  if (status === '0' || status === '1') return 'yellow';
  return 'slate';
}
