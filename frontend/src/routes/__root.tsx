import type { ReactNode } from 'react';
import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query';
import {
  HeadContent,
  Outlet,
  Scripts,
  createRootRouteWithContext,
  useRouterState,
} from '@tanstack/react-router';
import appCss from '../styles.css?url';
import { api } from '@/lib/api';
import { Layout } from '@/components/layout';
import {
  AccessCheckingPage,
  AccessDeniedPage,
  NotFoundPage,
  RouteErrorPage,
} from '@/components/error-pages';

const themeScript = `try {
  document.documentElement.dataset.theme =
    localStorage.getItem('ns.theme') === 'dark' ? 'dark' : 'light';
} catch {
  document.documentElement.dataset.theme = 'light';
}`;

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  head: () => ({
    meta: [
      { charSet: 'utf-8' },
      { name: 'viewport', content: 'width=device-width, initial-scale=1' },
      { title: 'Nacos Switch' },
    ],
    links: [
      { rel: 'stylesheet', href: appCss },
      { rel: 'icon', href: '/favicon.svg', type: 'image/svg+xml' },
    ],
  }),
  shellComponent: RootDocument,
  component: RootComponent,
  notFoundComponent: NotFoundPage,
  errorComponent: RouteErrorPage,
});

function RootDocument({ children }: { children: ReactNode }) {
  return (
    <html lang="zh-CN" suppressHydrationWarning>
      <head>
        <HeadContent />
        <script dangerouslySetInnerHTML={{ __html: themeScript }} />
      </head>
      <body>
        {children}
        <Scripts />
      </body>
    </html>
  );
}

function RootComponent() {
  const { queryClient } = Route.useRouteContext();
  return (
    <QueryClientProvider client={queryClient}>
      <RootContent />
    </QueryClientProvider>
  );
}

function RootContent() {
  const notFound = useRouterState({
    select: state => state.matches.some(match => match._notFound || match.status === 'notFound'),
  });
  const health = useQuery({
    queryKey: ['access-health'],
    queryFn: () => api.get<{ status: string }>('/api/health'),
    retry: false,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  });
  const denied = health.error instanceof Error && health.error.message.includes('访问白名单');

  if (notFound) return <NotFoundPage />;
  if (health.isPending) return <AccessCheckingPage />;
  if (denied) return <AccessDeniedPage onRetry={() => void health.refetch()} />;

  return (
    <Layout>
      <Outlet />
    </Layout>
  );
}
