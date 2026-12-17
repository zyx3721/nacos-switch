import { useEffect, useState, type ReactNode } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link2, Eye, EyeOff } from 'lucide-react';
import { toast } from 'sonner';
import { api, type SpugConfig, type SpugVersionInfo } from '@/lib/api';
import { SpugLogo } from '@/components/SpugLogo';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Input, Select } from '@/components/ui/input';
import { Spinner, Switch } from '@/components/ui/primitives';

type Form = {
  baseUrl: string;
  username: string;
  password: string;
  version: 'auto' | '3.x' | '4.x';
  enabled: boolean;
  cacheMinutes: number;
  requestTimeoutSec: number;
};

const emptyForm: Form = {
  baseUrl: '',
  username: '',
  password: '',
  version: 'auto',
  enabled: false,
  cacheMinutes: 60,
  requestTimeoutSec: 60,
};

function formatLocalTime(value: string): string {
  if (!value) return '';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  const pad = (part: number) => String(part).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

export function SpugConfigDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const queryClient = useQueryClient();
  const [form, setForm] = useState<Form>(emptyForm);
  const [loaded, setLoaded] = useState(false);
  const [showPassword, setShowPassword] = useState(false);

  const config = useQuery({
    queryKey: ['spug-config'],
    queryFn: () => api.get<SpugConfig>('/api/spug/config'),
    enabled: open,
  });

  useEffect(() => {
    if (!open) {
      setLoaded(false);
      setShowPassword(false);
      return;
    }
    if (!config.data || loaded) return;
    setForm({
      baseUrl: config.data.baseUrl ?? '',
      username: config.data.username ?? '',
      password: '',
      version:
        config.data.version === '3.x' || config.data.version === '4.x'
          ? config.data.version
          : 'auto',
      enabled: config.data.enabled,
      cacheMinutes: config.data.cacheMinutes ?? 60,
      requestTimeoutSec: config.data.requestTimeoutSec ?? 60,
    });
    setLoaded(true);
  }, [open, config.data, loaded]);

  const update = <K extends keyof Form>(key: K, value: Form[K]) =>
    setForm(previous => ({ ...previous, [key]: value }));

  const save = useMutation({
    mutationFn: () => api.put<SpugConfig>('/api/spug/config', form),
    onSuccess: () => {
      toast.success('Spug 连接配置已保存');
      void queryClient.invalidateQueries({ queryKey: ['spug-config'] });
      void queryClient.invalidateQueries({ queryKey: ['spug-apps'] });
      void queryClient.invalidateQueries({ queryKey: ['spug-deploys'] });
      onOpenChange(false);
    },
    onError: error => toast.error((error as Error).message),
  });

  const validateForm = () => {
    if (!form.baseUrl.trim()) {
      toast.error('Spug 地址不能为空');
      return false;
    }
    if (!form.username.trim()) {
      toast.error('用户名不能为空');
      return false;
    }
    if (!form.password && !config.data?.hasPassword) {
      toast.error('密码不能为空');
      return false;
    }
    if (!isSpugUrl(form.baseUrl.trim())) {
      toast.error('Spug 地址格式不正确');
      return false;
    }
    if (form.cacheMinutes < 1 || form.cacheMinutes > 1440) {
      toast.error('缓存时长必须在 1-1440 分钟之间');
      return false;
    }
    if (form.requestTimeoutSec < 5 || form.requestTimeoutSec > 300) {
      toast.error('请求超时必须在 5-300 秒之间');
      return false;
    }
    return true;
  };

  const handleSave = () => {
    if (validateForm()) save.mutate();
  };

  const test = useMutation({
    mutationFn: () => api.post<SpugVersionInfo>('/api/spug/test', form),
    onSuccess: () => {
      toast.success('测试连接成功');
      void queryClient.invalidateQueries({ queryKey: ['spug-config'] });
    },
    onError: error => toast.error((error as Error).message),
  });

  const handleTest = () => {
    if (validateForm()) test.mutate();
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[760px]">
        <DialogHeader>
          <div className="flex items-center gap-2">
            <SpugLogo size={20} className="text-[var(--ns-accent-strong)]" />
            <DialogTitle>Spug 连接设置</DialogTitle>
          </div>
          <DialogDescription>
            用于查询 Spug 应用、发布配置与主机，并在实例页创建发布申请
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-4">
          <FormRow label="Spug 地址" required>
            <Input
              value={form.baseUrl}
              onChange={event => update('baseUrl', event.target.value)}
              placeholder="http://spug.example.com"
            />
          </FormRow>
          <FormRow label="版本策略" hint="auto 会登录后探测发布申请端点，并默认按 3.x 能力处理">
            <Select
              value={form.version}
              onChange={event =>
                update('version', event.target.value as Form['version'])
              }
            >
              <option value="auto">自动探测</option>
              <option value="3.x">Spug 3.x</option>
              <option value="4.x">Spug 4.x</option>
            </Select>
          </FormRow>
          <FormRow label="用户名" required>
            <Input
              value={form.username}
              onChange={event => update('username', event.target.value)}
              placeholder="建议使用发布专用账号"
            />
          </FormRow>
          <FormRow label="密码" required hint="留空沿用已保存密码">
            <div className="relative">
              <Input
                type={showPassword ? 'text' : 'password'}
                value={form.password}
                onChange={event => update('password', event.target.value)}
                placeholder={config.data?.hasPassword ? '已设置，留空保持不变' : '请输入密码'}
                className="ns-input-affix"
              />
              <AppTooltip
                label={showPassword ? '隐藏密码' : '显示密码'}
                placement="top"
                className="absolute right-1 top-1/2 -translate-y-1/2"
              >
                <button
                  type="button"
                  onClick={() => setShowPassword(value => !value)}
                  aria-label={showPassword ? '隐藏密码' : '显示密码'}
                  aria-pressed={showPassword}
                  className="flex h-8 w-8 items-center justify-center rounded-md text-[var(--ns-text-muted)] transition-colors hover:bg-[var(--ns-hover)] hover:text-[var(--ns-text)]"
                >
                  {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </AppTooltip>
            </div>
          </FormRow>
          <FormRow
            label="缓存时长"
            hint="Spug 客户端、Token 与应用/发布配置/主机/环境/版本列表的缓存时长，单位为分钟，范围为：1-1440，默认 60；Token 过期后下次请求会自动重新登录"
          >
            <Input
              type="number"
              min={1}
              max={1440}
              value={form.cacheMinutes}
              onChange={event => update('cacheMinutes', Number(event.target.value))}
              onBlur={() => {
                const value = Number.isFinite(form.cacheMinutes)
                  ? Math.trunc(form.cacheMinutes)
                  : 60;
                update('cacheMinutes', Math.min(1440, Math.max(1, value)));
              }}
            />
          </FormRow>
          <FormRow
            label="请求超时"
            hint="单次 Spug HTTP 请求的超时秒数，范围为：5-300，默认 60；版本列表需实时执行 git 操作，仓库较慢时可适当调大"
          >
            <Input
              type="number"
              min={5}
              max={300}
              value={form.requestTimeoutSec}
              onChange={event => update('requestTimeoutSec', Number(event.target.value))}
              onBlur={() => {
                const value = Number.isFinite(form.requestTimeoutSec)
                  ? Math.trunc(form.requestTimeoutSec)
                  : 60;
                update('requestTimeoutSec', Math.min(300, Math.max(5, value)));
              }}
            />
          </FormRow>
          <FormRow label="启用">
            <div className="flex items-center gap-3 pt-1.5">
              <Switch
                checked={form.enabled}
                onChange={value => update('enabled', value)}
                label="启用 Spug 发布联动"
              />
              <span className="text-xs text-[var(--ns-text-muted)]">
                {config.data?.lastCheckAt
                  ? `最近测试：${formatLocalTime(config.data.lastCheckAt)}`
                  : '尚未测试连接'}
              </span>
            </div>
          </FormRow>
        </DialogBody>
        <DialogFooter>
          <Button
            variant="success"
            onClick={handleTest}
            disabled={test.isPending || save.isPending}
          >
            {test.isPending ? <Spinner /> : <Link2 />}
            测试连接
          </Button>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={handleSave} disabled={save.isPending || test.isPending}>
            {save.isPending ? <Spinner /> : null}
            保存
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function isSpugUrl(value: string): boolean {
  try {
    const url = new URL(value);
    return (url.protocol === 'http:' || url.protocol === 'https:') && Boolean(url.host);
  } catch {
    return false;
  }
}

function FormRow({
  label,
  required = false,
  hint,
  children,
}: {
  label: string;
  required?: boolean;
  hint?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="grid gap-2 sm:grid-cols-[112px_1fr] sm:items-start sm:gap-4">
      <div className="text-sm leading-5 text-[var(--ns-text-muted)] sm:pt-2.5 sm:text-right">
        {required ? <span className="mr-1 text-[var(--ns-danger)]">*</span> : null}
        {label}
      </div>
      <div className="min-w-0">
        {children}
        {hint ? (
          <p className="mt-1.5 text-xs leading-5 text-[var(--ns-text-muted)]">{hint}</p>
        ) : null}
      </div>
    </div>
  );
}
