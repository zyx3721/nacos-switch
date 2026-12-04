import { Link, useRouter } from '@tanstack/react-router';
import { ArrowLeft, Home, RefreshCcw, SearchX, ShieldAlert } from 'lucide-react';

export function NotFoundPage() {
  return (
    <main className="ns-error-shell">
      <div className="ns-error-grid" aria-hidden="true" />
      <section className="ns-error-card">
        <div className="ns-error-icon">
          <SearchX size={28} aria-hidden="true" />
        </div>
        <div className="ns-gradient-text ns-error-code">404</div>
        <h1 className="ns-gradient-text ns-error-title">页面不存在</h1>
        <p className="ns-error-desc">
          当前访问的页面不存在，或已经被移动。请返回首页后重新选择需要访问的功能。
        </p>
        <div className="ns-error-actions">
          <Link to="/" className="ns-btn ns-error-primary">
            <Home aria-hidden="true" />
            返回首页
          </Link>
          <button
            type="button"
            className="ns-btn ns-btn-outline"
            onClick={() => window.history.back()}
          >
            <ArrowLeft aria-hidden="true" />
            返回上一页
          </button>
        </div>
      </section>
    </main>
  );
}

export function AccessCheckingPage() {
  return (
    <main className="ns-error-shell ns-error-shell-plain">
      <div className="ns-error-grid" aria-hidden="true" />
      <div className="relative z-[1] flex items-center gap-2 text-sm text-[var(--ns-text-muted)]">
        <RefreshCcw className="h-4 w-4 animate-spin" aria-hidden="true" />
        正在检查访问权限
      </div>
    </main>
  );
}

export function AccessDeniedPage({ onRetry }: { onRetry: () => void }) {
  return (
    <main className="ns-error-shell">
      <div className="ns-error-grid" aria-hidden="true" />
      <section className="ns-error-card">
        <div className="ns-error-icon ns-error-icon-danger">
          <ShieldAlert size={28} aria-hidden="true" />
        </div>
        <div className="ns-gradient-text ns-error-code">403</div>
        <h1 className="ns-gradient-text ns-error-title">无法访问</h1>
        <p className="ns-error-desc">当前来源地址不在访问白名单内，请联系管理员添加后再访问。</p>
        <div className="ns-error-actions">
          <button type="button" className="ns-btn ns-error-primary" onClick={onRetry}>
            <RefreshCcw aria-hidden="true" />
            重新检查
          </button>
        </div>
      </section>
    </main>
  );
}

function errorDetail(error: unknown): string {
  if (error instanceof Error) return error.stack || error.message;
  return String(error);
}

export function RouteErrorPage({ error, reset }: { error: unknown; reset: () => void }) {
  const router = useRouter();
  console.error(error);

  return (
    <main className="ns-error-shell">
      <div className="ns-error-grid" aria-hidden="true" />
      <section className="ns-error-card">
        <div className="ns-error-icon ns-error-icon-danger">
          <ShieldAlert size={28} aria-hidden="true" />
        </div>
        <h1 className="ns-error-title">页面加载失败</h1>
        <p className="ns-error-desc">页面加载过程中出现异常，可以重试或返回首页。</p>
        {import.meta.env.DEV ? <pre className="ns-error-detail">{errorDetail(error)}</pre> : null}
        <div className="ns-error-actions">
          <button
            type="button"
            className="ns-btn ns-error-primary"
            onClick={() => {
              void router.invalidate();
              reset();
            }}
          >
            <RefreshCcw aria-hidden="true" />
            重试
          </button>
          <Link to="/" className="ns-btn ns-btn-outline">
            <Home aria-hidden="true" />
            返回首页
          </Link>
        </div>
      </section>
    </main>
  );
}
