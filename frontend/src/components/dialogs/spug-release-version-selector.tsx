import type {
  SpugCommit,
  SpugPreviewResult,
  SpugServicePreview,
  SpugVersions,
} from '@/lib/api';
import { Field } from '@/components/dialogs/spug-release-preview';
import { Select } from '@/components/ui/input';
import { OptionCombobox } from '@/components/ui/option-combobox';

export type VersionMode = 'branch' | 'tag';

export type DeployVersionSelection = {
  mode: VersionMode;
  branch: string;
  commit: string;
  tag: string;
};

export type AppConfigTarget = {
  deployId: number;
  appName: string;
  deployName: string;
  serviceNames: string[];
  services: SpugServicePreview[];
  versionRequired: boolean;
  versions?: SpugVersions;
  error?: string;
};

function formatCommitTime(value: string): string {
  const text = (value || '').trim().replace('T', ' ');
  return text ? text.slice(0, 16) : '';
}

function branchNames(target: AppConfigTarget): string[] {
  return Object.keys(target.versions?.branches ?? {});
}

function preferredBranch(target: AppConfigTarget): string {
  const names = branchNames(target);
  const preferred = names.find(name => name.toLowerCase() === 'v1.0.0');
  return preferred ?? names[0] ?? '';
}

export function buildAppConfigTargets(data?: SpugPreviewResult): AppConfigTarget[] {
  if (!data) return [];
  const targets = new Map<number, AppConfigTarget>();
  for (const service of data.services) {
    const existing = targets.get(service.deployId);
    if (existing) {
      existing.services.push(service);
      if (!existing.serviceNames.includes(service.serviceName)) {
        existing.serviceNames.push(service.serviceName);
      }
      existing.versionRequired = existing.versionRequired || service.versionRequired;
      continue;
    }
    targets.set(service.deployId, {
      deployId: service.deployId,
      appName: service.appName || service.deployName.split(' · ')[0] || service.deployName,
      deployName: service.deployName,
      serviceNames: [service.serviceName],
      services: [service],
      versionRequired: service.versionRequired,
      versions: data.versions[String(service.deployId)],
      error: data.versionErrors?.[String(service.deployId)],
    });
  }
  return Array.from(targets.values());
}

export function defaultVersionSelection(target: AppConfigTarget): DeployVersionSelection {
  return { mode: 'branch', branch: preferredBranch(target), commit: '', tag: '' };
}

export function normalizeVersionSelection(
  target: AppConfigTarget,
  selection: DeployVersionSelection
): DeployVersionSelection {
  if (selection.mode === 'tag') return selection;
  const branches = target.versions?.branches ?? {};
  if (!selection.branch || !(selection.branch in branches)) {
    return { ...selection, branch: preferredBranch(target), commit: '' };
  }
  const commits = branches[selection.branch] ?? [];
  if (selection.commit && !commits.some(item => item.id === selection.commit)) {
    return { ...selection, commit: '' };
  }
  return selection;
}

export function isVersionSelectionReady(selection?: DeployVersionSelection): boolean {
  if (!selection) return false;
  return selection.mode === 'branch'
    ? Boolean(selection.branch && selection.commit)
    : Boolean(selection.tag.trim());
}

export function versionTargetEmpty(target: AppConfigTarget): boolean {
  return (
    !target.error &&
    branchNames(target).length === 0 &&
    Object.keys(target.versions?.tags ?? {}).length === 0
  );
}

function buildCommitOptions(commits: SpugCommit[]) {
  return commits.map(item => {
    const lines = (item.message || '').trim().split(/\r?\n/);
    const title = (lines[0] ?? '').trim();
    const rest = lines.slice(1).join(' ').replace(/\s+/g, ' ').trim();
    const shortId = item.id.slice(0, 8);
    const author = item.author || '';
    const label = [shortId, author, title].filter(Boolean).join(' · ');
    const tooltip = [title ? `${shortId} · ${title}` : shortId, author, rest]
      .filter(Boolean)
      .join('\n');
    return { value: item.id, label, hint: formatCommitTime(item.date), tooltip };
  });
}

export function VersionSelectorFields({
  target,
  selection,
  onChange,
}: {
  target: AppConfigTarget;
  selection: DeployVersionSelection;
  onChange: (next: DeployVersionSelection) => void;
}) {
  const branches = branchNames(target);
  const commits =
    selection.mode === 'branch' && selection.branch
      ? (target.versions?.branches[selection.branch] ?? [])
      : [];
  const tags = Object.keys(target.versions?.tags ?? {});
  const branchSelectOptions = branches.map(name => ({ value: name, label: name }));
  const commitSelectOptions = buildCommitOptions(commits);
  const tagSelectOptions = tags.map(name => ({ value: name, label: name }));
  return (
    <>
      <Field label="版本方式">
        <Select
          value={selection.mode}
          onChange={event =>
            onChange({
              ...selection,
              mode: event.target.value as VersionMode,
              commit: '',
              tag: '',
            })
          }
        >
          <option value="branch">分支与提交</option>
          <option value="tag">标签</option>
        </Select>
      </Field>
      {selection.mode === 'branch' ? (
        <>
          <Field label="分支" required>
            <OptionCombobox
              value={selection.branch}
              options={branchSelectOptions}
              onChange={next => onChange({ ...selection, branch: next, commit: '' })}
              placeholder="搜索或选择分支"
              ariaLabel="分支"
              emptyText="没有匹配的分支"
            />
          </Field>
          <Field label="提交" required>
            <OptionCombobox
              value={selection.commit}
              options={commitSelectOptions}
              onChange={next => onChange({ ...selection, commit: next })}
              placeholder="搜索或选择提交"
              ariaLabel="提交"
              emptyText="没有匹配的提交"
              disabled={!selection.branch}
            />
          </Field>
        </>
      ) : (
        <Field label="标签" required>
          <OptionCombobox
            value={selection.tag}
            options={tagSelectOptions}
            onChange={next => onChange({ ...selection, tag: next })}
            placeholder="输入或选择标签"
            ariaLabel="标签"
            emptyText="没有匹配的标签"
            allowCustom
          />
        </Field>
      )}
    </>
  );
}

export function VersionTargetNotice({
  target,
  loading,
  onReload,
  className,
}: {
  target: AppConfigTarget;
  loading: boolean;
  onReload: () => void;
  className?: string;
}) {
  if (target.error) {
    return (
      <div
        className={`flex flex-wrap items-center gap-2 rounded-lg border border-red-500/25 bg-red-500/10 px-3 py-2 text-xs text-[var(--ns-danger)] ${className ?? ''}`}
      >
        <span>
          {target.deployName}（{target.serviceNames.join('、')}）版本列表加载失败：
          {target.error}
        </span>
        <button
          type="button"
          className="cursor-pointer underline underline-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
          disabled={loading}
          onClick={onReload}
        >
          {loading ? '重新加载中' : '重新加载'}
        </button>
      </div>
    );
  }
  if (versionTargetEmpty(target)) {
    return (
      <div
        className={`flex flex-wrap items-center gap-2 text-xs text-[var(--ns-warning)] ${className ?? ''}`}
      >
        <span>{target.deployName} 未返回分支或标签，请到 Spug 确认仓库状态</span>
        <button
          type="button"
          className="cursor-pointer underline underline-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
          disabled={loading}
          onClick={onReload}
        >
          {loading ? '重新加载中' : '重新加载'}
        </button>
      </div>
    );
  }
  return null;
}
