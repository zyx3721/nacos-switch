import { useEffect, useState, type ReactNode } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link2, PlugZap } from 'lucide-react';
import { toast } from 'sonner';
import { api, type SpugConfig, type SpugVersionInfo } from '@/lib/api';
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
  authMode: 'password' | 'token';
  username: string;
  password: string;
  token: string;
  version: 'auto' | '3.x' | '4.x';
  enabled: boolean;
};

const emptyForm: Form = {
  baseUrl: '',
  authMode: 'password',
  username: '',
  password: '',
  token: '',
  version: 'auto',
  enabled: false,
};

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

  const config = useQuery({
    queryKey: ['spug-config'],
    queryFn: () => api.get<SpugConfig>('/api/spug/config'),
    enabled: open,
  });

  useEffect(() => {
    if (!open) {
      setLoaded(false);
      return;
    }
    if (!config.data || loaded) return;
    setForm({
      baseUrl: config.data.baseUrl ?? '',
      authMode: config.data.authMode === 'token' ? 'token' : 'password',
      username: config.data.username ?? '',
      password: '',
      token: '',
      version:
        config.data.version === '3.x' || config.data.version === '4.x'
          ? config.data.version
          : 'auto',
      enabled: config.data.enabled,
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
      onOpenChange(false);
    },
    onError: error => toast.error((error as Error).message),
  });

  const validateForm = () => {
    if (!form.baseUrl.trim()) {
      toast.error('Spug 地址不能为空');
      return false;
    }
    if (form.authMode === 'password') {
      if (!form.username.trim()) {
        toast.error('用户名不能为空');
        return false;
      }
      if (!form.password && !config.data?.hasPassword) {
        toast.error('密码不能为空');
        return false;
      }
    } else if (!form.token && !config.data?.hasToken) {
      toast.error('X-Token 不能为空');
      return false;
    }
    if (!isSpugUrl(form.baseUrl.trim())) {
      toast.error('Spug 地址格式不正确');
      return false;
    }
    return true;
  };

  const handleSave = () => {
    if (validateForm()) save.mutate();
  };

  const test = useMutation({
    mutationFn: () => api.post<SpugVersionInfo>('/api/spug/test', form),
    onSuccess: () => toast.success('测试连接成功'),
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
            <PlugZap size={18} className="text-[var(--ns-accent-strong)]" aria-hidden="true" />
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
          <FormRow label="认证方式">
            <Select
              value={form.authMode}
              onChange={event => update('authMode', event.target.value as Form['authMode'])}
            >
              <option value="password">用户名与密码</option>
              <option value="token">X-Token</option>
            </Select>
          </FormRow>
          {form.authMode === 'password' ? (
            <>
              <FormRow label="用户名" required>
                <Input
                  value={form.username}
                  onChange={event => update('username', event.target.value)}
                  placeholder="建议使用发布专用账号"
                />
              </FormRow>
              <FormRow label="密码" required hint="留空沿用已保存密码">
                <Input
                  type="password"
                  value={form.password}
                  onChange={event => update('password', event.target.value)}
                  placeholder={config.data?.hasPassword ? '已设置，留空保持不变' : '请输入密码'}
                />
              </FormRow>
            </>
          ) : (
            <FormRow label="X-Token" required hint="Spug 登录后的 access_token，长期未使用会失效">
              <Input
                type="password"
                value={form.token}
                onChange={event => update('token', event.target.value)}
                placeholder={config.data?.hasToken ? '已设置，留空保持不变' : '请输入 X-Token'}
              />
            </FormRow>
          )}
          <FormRow label="启用">
            <div className="flex items-center gap-3 pt-1.5">
              <Switch
                checked={form.enabled}
                onChange={value => update('enabled', value)}
                label="启用 Spug 发布联动"
              />
              <span className="text-xs text-[var(--ns-text-muted)]">
                {config.data?.lastCheckAt
                  ? `最近测试：${config.data.lastCheckAt}`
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
