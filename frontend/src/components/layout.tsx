import { useEffect, useId, useMemo, useState, type ReactNode } from 'react';
import { Link, useRouterState } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import {
  AlertTriangle,
  Boxes,
  CheckCircle2,
  ChevronRight,
  Cpu,
  FileCode2,
  Info,
  LayoutDashboard,
  Loader2,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  ScrollText,
  Settings2,
  Sun,
  XCircle,
} from 'lucide-react';
import { cn } from '@/lib/utils';
import { formatErrorMessage } from '@/lib/error-message';
import { toast } from 'sonner';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { Toaster } from '@/components/ui/sonner';
import { OperationProgressProvider } from '@/components/operations/operation-progress-provider';
import { BackgroundOperationsButton } from '@/components/operations/background-operations-button';
import { OnlineVisitorsButton } from '@/components/visitors/online-visitors-button';

const navigation = [
  { to: '/', label: '概览', icon: LayoutDashboard },
  { to: '/instances', label: '实例管理', icon: Boxes },
  { to: '/environments', label: '环境配置', icon: Settings2 },
  { to: '/nginx', label: 'Nginx 配置', icon: FileCode2 },
  { to: '/agents', label: 'Agent 管理', icon: Cpu },
  { to: '/audit', label: '审计日志', icon: ScrollText },
];

type Theme = 'light' | 'dark';

function readTheme(): Theme {
  if (typeof window === 'undefined') return 'light';
  return window.localStorage.getItem('ns.theme') === 'dark' ? 'dark' : 'light';
}

export function Layout({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const pathname = useRouterState({ select: state => state.location.pathname });
  const resolvedPathname = useRouterState({
    select: state => state.resolvedLocation?.pathname ?? state.location.pathname,
  });
  const [sidebarOpen, setSidebarOpen] = useState(true);
  const [theme, setTheme] = useState<Theme>('light');
  const [themeReady, setThemeReady] = useState(false);

  useEffect(() => {
    setTheme(readTheme());
    setThemeReady(true);
  }, []);

  useEffect(() => {
    if (!themeReady) return;
    document.documentElement.dataset.theme = theme;
    window.localStorage.setItem('ns.theme', theme);
  }, [theme, themeReady]);

  const current = useMemo(() => {
    const match = navigation
      .filter(item => (item.to === '/' ? pathname === '/' : pathname.startsWith(item.to)))
      .sort((left, right) => right.to.length - left.to.length)[0];
    return match ?? navigation[0];
  }, [pathname]);

  const isActive = (to: string) =>
    to === '/' ? pathname === '/' : pathname === to || pathname.startsWith(`${to}/`);
  const activeIndex = navigation.findIndex(item => isActive(item.to));

  return (
    <OperationProgressProvider>
      <div className="ns-app max-md:flex-col">
        <aside
          className={cn(
            'ns-sidebar z-30 hidden shrink-0 flex-col border-r transition-all duration-300 md:flex',
            sidebarOpen ? 'w-[240px]' : 'w-16'
          )}
        >
          <div
            className="flex min-h-16 items-center gap-3 border-b px-3 py-4"
            style={{ borderColor: 'var(--ns-border)' }}
          >
            <BrandLogo />
            {sidebarOpen ? (
              <div className="min-w-0">
                <p className="ns-gradient-text truncate text-base font-bold">Nacos Switch</p>
                <p className="truncate text-xs tracking-[0.16em] text-[var(--ns-text-muted)]">
                  Nacos on-off Plane
                </p>
              </div>
            ) : null}
          </div>

          <nav className="relative flex flex-1 flex-col overflow-y-auto px-3 pb-3 pt-4">
            {activeIndex >= 0 ? (
              <span
                className="ns-sidebar-active"
                aria-hidden="true"
                style={{ top: `calc(1rem + ${activeIndex * 50}px)` }}
              />
            ) : null}
            <div className="relative z-10 flex flex-col gap-1">
              {navigation.map(item => {
                const Icon = item.icon;
                const active = isActive(item.to);
                const link = (
                  <Link
                    key={item.to}
                    to={item.to}
                    className={cn(
                      'ns-nav-item flex h-[46px] items-center',
                      sidebarOpen ? 'gap-3 px-3' : 'justify-center px-2',
                      active && 'ns-nav-item-active'
                    )}
                    aria-current={active ? 'page' : undefined}
                  >
                    <Icon className="h-[17px] w-[17px] shrink-0" />
                    {sidebarOpen ? (
                      <span className="truncate text-sm font-medium">{item.label}</span>
                    ) : null}
                  </Link>
                );
                return sidebarOpen ? (
                  link
                ) : (
                  <AppTooltip key={item.to} label={item.label}>
                    {link}
                  </AppTooltip>
                );
              })}
            </div>
          </nav>

          <div
            className="flex items-center justify-center border-t py-3"
            style={{ borderColor: 'var(--ns-border)' }}
          >
            <AppTooltip label={sidebarOpen ? '收起侧边栏' : '展开侧边栏'} placement="top">
              <button
                type="button"
                onClick={() => setSidebarOpen(value => !value)}
                className="ns-btn ns-btn-outline ns-btn-icon"
                aria-label={sidebarOpen ? '收起侧边栏' : '展开侧边栏'}
              >
                {sidebarOpen ? <PanelLeftClose /> : <PanelLeftOpen />}
              </button>
            </AppTooltip>
          </div>
        </aside>

        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          <header className="ns-header sticky top-0 z-20 flex h-16 shrink-0 items-center justify-between px-4 md:px-6">
            <div className="flex min-w-0 items-center gap-2">
              <span className="hidden whitespace-nowrap text-sm text-[var(--ns-text-muted)] lg:inline">
                Nacos Switch 控制台
              </span>
              <ChevronRight className="hidden h-3.5 w-3.5 text-[var(--ns-text-muted)] lg:block" />
              <span className="truncate text-sm font-medium text-[var(--ns-text)]">
                {current.label}
              </span>
            </div>

            <div className="flex items-center gap-2">
              <OnlineVisitorsButton />
              <BackgroundOperationsButton />
              <AppTooltip label="刷新当前页面数据" placement="bottom">
                <button
                  type="button"
                  onClick={async () => {
                    await queryClient.refetchQueries({ type: 'active' });
                    const failedQuery = queryClient
                      .getQueryCache()
                      .findAll({ type: 'active' })
                      .find(query => query.state.status === 'error');
                    if (failedQuery) {
                      toast.error(
                        `刷新失败：${formatErrorMessage(failedQuery.state.error, '请稍后重试')}`,
                        { id: 'refresh-error' }
                      );
                      return;
                    }
                    toast.success('当前页面数据已刷新');
                  }}
                  className="ns-btn ns-btn-outline ns-btn-icon"
                  aria-label="刷新当前页面数据"
                >
                  <RefreshCw />
                </button>
              </AppTooltip>
              <AppTooltip
                label={theme === 'light' ? '切换深色背景' : '切换浅色背景'}
                placement="bottom"
              >
                <button
                  type="button"
                  onClick={() => setTheme(value => (value === 'light' ? 'dark' : 'light'))}
                  className="ns-btn ns-btn-outline ns-btn-icon"
                  aria-label={theme === 'light' ? '切换深色背景' : '切换浅色背景'}
                >
                  {theme === 'light' ? <Moon /> : <Sun />}
                </button>
              </AppTooltip>
            </div>
          </header>

          <nav className="ns-header flex shrink-0 gap-1 overflow-x-auto border-t px-2 py-2 md:hidden">
            {navigation.map(item => (
              <Link
                key={item.to}
                to={item.to}
                className={cn(
                  'ns-nav-item whitespace-nowrap px-3 py-1.5 text-xs',
                  isActive(item.to) && 'ns-nav-item-active'
                )}
              >
                {item.label}
              </Link>
            ))}
          </nav>

          <main className="min-h-0 flex-1 overflow-y-auto p-4 md:p-6">
            <div key={resolvedPathname} className="ns-page-enter">
              {children}
            </div>
          </main>
        </div>
        <Toaster
          position="top-right"
          theme={theme}
          closeButton
          expand
          visibleToasts={8}
          gap={10}
          duration={3000}
          offset={{ top: 28, right: 20 }}
          mobileOffset={{ top: 16, right: 12, left: 12 }}
          swipeDirections={[]}
          icons={{
            success: <CheckCircle2 size={18} />,
            error: <XCircle size={18} />,
            warning: <AlertTriangle size={18} />,
            info: <Info size={18} />,
            loading: <Loader2 className="ns-toast-spin" size={18} />,
          }}
        />
      </div>
    </OperationProgressProvider>
  );
}

function BrandLogo() {
  const uid = useId().replace(/:/g, '');
  const gradientId = `ns-logo-${uid}`;
  return (
    <svg viewBox="0 0 48 48" className="h-9 w-9 shrink-0 drop-shadow-sm" aria-hidden="true">
      <defs>
        <linearGradient
          id={gradientId}
          x1="6"
          y1="4"
          x2="42"
          y2="44"
          gradientUnits="userSpaceOnUse"
        >
          <stop offset="0" stopColor="#3b82f6" />
          <stop offset="0.52" stopColor="#06b6d4" />
          <stop offset="1" stopColor="#10b981" />
        </linearGradient>
      </defs>
      <rect width="48" height="48" rx="12" fill={`url(#${gradientId})`} />
      <path
        d="M9 25h7l4-9 8 18 4-9h7"
        fill="none"
        stroke="#ffffff"
        strokeWidth="3.2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}
