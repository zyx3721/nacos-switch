const networkErrorMarkers = [
  'failed to fetch',
  'fetch failed',
  'load failed',
  'networkerror',
  'network request failed',
  'err_connection',
  'err_network',
];

export function formatErrorMessage(error: unknown, fallback = '请求失败'): string {
  const rawMessage =
    typeof error === 'string' ? error : error instanceof Error ? error.message : '';
  const message = rawMessage.trim();
  if (!message) return fallback;
  const normalized = message.toLowerCase();
  if (networkErrorMarkers.some(marker => normalized.includes(marker))) {
    return '无法连接服务端，请确认前后端服务是否正常运行';
  }
  return message;
}
