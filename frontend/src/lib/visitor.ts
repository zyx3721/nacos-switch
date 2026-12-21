const visitorPathLabels: Array<[string, string]> = [
  ['/instances', '实例管理'],
  ['/environments', '环境配置'],
  ['/nginx', 'Nginx 配置'],
  ['/agents', 'Agent 管理'],
  ['/audit', '审计日志'],
];

// visitorPathLabel 将路由路径转换为页面名称。
export function visitorPathLabel(path: string): string {
  const clean = path.split('?')[0];
  if (!clean || clean === '/') return '概览';
  const matched = visitorPathLabels.find(
    ([prefix]) => clean === prefix || clean.startsWith(`${prefix}/`)
  );
  return matched ? matched[1] : '控制台';
}

// visitorUserAgentLabel 将 User-Agent 归纳为浏览器与系统名称。
export function visitorUserAgentLabel(userAgent: string): string {
  const ua = userAgent || '';
  if (!ua) return '未知客户端';
  const browser = ua.includes('Edg/')
    ? 'Edge'
    : ua.includes('OPR/')
      ? 'Opera'
      : ua.includes('Chrome/')
        ? 'Chrome'
        : ua.includes('Firefox/')
          ? 'Firefox'
          : ua.includes('Safari/')
            ? 'Safari'
            : ua.includes('curl')
              ? 'curl'
              : '未知浏览器';
  const system = ua.includes('Windows')
    ? 'Windows'
    : ua.includes('Android')
      ? 'Android'
      : ua.includes('iPhone') || ua.includes('iPad')
        ? 'iOS'
        : ua.includes('Mac OS X')
          ? 'macOS'
          : ua.includes('Linux')
            ? 'Linux'
            : '';
  return system ? `${browser} · ${system}` : browser;
}

// visitorRelativeTime 将时间转换为相对指定时刻的中文描述。
export function visitorRelativeTime(value: string, now: number = Date.now()): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '-';
  const seconds = Math.max(0, Math.round((now - date.getTime()) / 1000));
  if (seconds < 5) return '刚刚';
  if (seconds < 60) return `${seconds} 秒前`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes} 分钟前`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  return `${Math.floor(hours / 24)} 天前`;
}
