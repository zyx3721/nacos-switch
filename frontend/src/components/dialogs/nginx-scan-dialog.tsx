import { useEffect, useMemo, useState } from 'react';
import { Search } from 'lucide-react';
import type { NginxScan, NginxTarget } from '@/lib/api';
import { cn } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Input, Select } from '@/components/ui/input';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { ErrorBox, Spinner } from '@/components/ui/primitives';

type ScanTab = 'locations' | 'servers' | 'markers';

const scanTabs: Array<{ id: ScanTab; label: string }> = [
  { id: 'locations', label: 'location 块' },
  { id: 'servers', label: 'upstream server' },
  { id: 'markers', label: '注释标记' },
];

const scanColumnWidths: Record<ScanTab, string[]> = {
  locations: ['18%', '41%', '41%'],
  servers: ['15%', '30%', '30%', '25%'],
  markers: ['60%', '40%'],
};

const scanEmptyText: Record<ScanTab, string> = {
  locations: '暂无 location 块',
  servers: '暂无 upstream server',
  markers: '暂无注释标记',
};

function matchesKeyword(values: Array<string | number>, keyword: string): boolean {
  if (!keyword) return true;
  return values.some(value => String(value).toLowerCase().includes(keyword));
}

function ScanColumns({ tab }: { tab: ScanTab }) {
  return (
    <colgroup>
      {scanColumnWidths[tab].map((width, index) => (
        <col key={`${tab}-${index}`} style={{ width }} />
      ))}
    </colgroup>
  );
}

export function NginxScanDialog({
  open,
  target,
  scan,
  loading,
  onOpenChange,
  onRetry,
}: {
  open: boolean;
  target: NginxTarget | null;
  scan: NginxScan | null;
  loading: boolean;
  onOpenChange: (open: boolean) => void;
  onRetry: () => void;
}) {
  const [selectedFile, setSelectedFile] = useState('');
  const [tab, setTab] = useState<ScanTab>('locations');
  const [query, setQuery] = useState('');

  const files = useMemo(() => {
    if (!scan) return [];
    const values = [...scan.locations, ...scan.servers, ...scan.markers]
      .map(item => item.file ?? '')
      .filter(Boolean);
    return Array.from(new Set(values)).sort();
  }, [scan]);

  useEffect(() => {
    if (!open) {
      setTab('locations');
      setSelectedFile('');
      setQuery('');
      return;
    }
    setSelectedFile(current => (current && files.includes(current) ? current : (files[0] ?? '')));
  }, [open, files]);

  const locations = useMemo(
    () => (scan?.locations ?? []).filter(item => !selectedFile || item.file === selectedFile),
    [scan, selectedFile]
  );
  const servers = useMemo(
    () => (scan?.servers ?? []).filter(item => !selectedFile || item.file === selectedFile),
    [scan, selectedFile]
  );
  const markers = useMemo(
    () => (scan?.markers ?? []).filter(item => !selectedFile || item.file === selectedFile),
    [scan, selectedFile]
  );
  const counts: Record<ScanTab, number> = {
    locations: locations.length,
    servers: servers.length,
    markers: markers.length,
  };
  const keyword = query.trim().toLowerCase();
  const visibleLocations = locations.filter(item =>
    matchesKeyword([`${item.start}-${item.end}`, ...item.addresses, ...item.proxyPasses], keyword)
  );
  const visibleServers = servers.filter(item =>
    matchesKeyword([item.line, item.address, item.upstream, item.serverCount], keyword)
  );
  const visibleMarkers = markers.filter(item =>
    matchesKeyword([item.address, `${item.lineStart}-${item.lineEnd}`], keyword)
  );
  const visibleCounts: Record<ScanTab, number> = {
    locations: visibleLocations.length,
    servers: visibleServers.length,
    markers: visibleMarkers.length,
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent wide className="h-[min(80vh,760px)]">
        <DialogHeader>
          <DialogTitle>配置解析{target?.name ? ` · ${target.name}` : ''}</DialogTitle>
        </DialogHeader>
        <DialogBody className="flex min-h-0 flex-1 flex-col gap-4 overflow-hidden">
          {loading && !scan ? (
            <div className="flex flex-1 items-center justify-center gap-2 text-sm text-[var(--ns-text-muted)]">
              <Spinner /> 解析中
            </div>
          ) : scan ? (
            <>
              <div className="flex shrink-0 flex-col gap-2">
                {files.length > 0 ? (
                  <div className="flex min-w-0 items-center gap-2">
                    <span className="shrink-0 text-xs text-[var(--ns-text-muted)]">配置文件</span>
                    <Select
                      aria-label="配置文件"
                      className="h-9 w-96 max-w-full text-xs"
                      value={selectedFile}
                      onChange={event => setSelectedFile(event.target.value)}
                    >
                      {files.map(file => (
                        <option key={file} value={file}>
                          {file}
                        </option>
                      ))}
                    </Select>
                  </div>
                ) : null}
                <div className="flex flex-wrap items-center gap-2">
                  <div className="flex flex-wrap gap-1">
                    {scanTabs.map(item => (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => setTab(item.id)}
                        className={cn(
                          'cursor-pointer rounded-lg border px-3 py-1.5 text-xs transition-all duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-blue-400/40',
                          tab === item.id
                            ? 'border-blue-400/50 bg-blue-500/10 text-[var(--ns-accent-strong)] shadow-sm'
                            : 'border-[var(--ns-border)] text-[var(--ns-text-muted)] hover:border-blue-400/50 hover:bg-blue-500/10 hover:text-[var(--ns-accent-strong)] hover:shadow-sm'
                        )}
                      >
                        {item.label}（{counts[item.id]}）
                      </button>
                    ))}
                  </div>
                  <div className="relative ml-auto w-64 shrink-0">
                    <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ns-text-muted)]" />
                    <Input
                      aria-label="搜索当前页签内容"
                      className="ns-search-input h-9 text-xs"
                      value={query}
                      onChange={event => setQuery(event.target.value)}
                      placeholder="搜索当前页签内容"
                    />
                  </div>
                </div>
              </div>
              <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-lg border border-[var(--ns-border)]">
                <div className="shrink-0 bg-[var(--ns-table-head-bg)] pr-2.5">
                  <table className="ns-data-table w-full table-fixed text-center text-sm">
                    <ScanColumns tab={tab} />
                    <thead className="text-center text-xs font-semibold text-[var(--ns-text-muted)]">
                      {tab === 'locations' ? (
                        <tr>
                          <th className="px-4 py-3 font-semibold">行号</th>
                          <th className="px-4 py-3 font-semibold">地址</th>
                          <th className="px-4 py-3 font-semibold">proxy_pass</th>
                        </tr>
                      ) : tab === 'servers' ? (
                        <tr>
                          <th className="px-4 py-3 font-semibold">行号</th>
                          <th className="px-4 py-3 font-semibold">地址</th>
                          <th className="px-4 py-3 font-semibold">upstream</th>
                          <th className="px-4 py-3 font-semibold">活动 server 数</th>
                        </tr>
                      ) : (
                        <tr>
                          <th className="px-4 py-3 font-semibold">地址</th>
                          <th className="px-4 py-3 font-semibold">行号</th>
                        </tr>
                      )}
                    </thead>
                  </table>
                </div>
                <div className="relative min-h-0 flex-1">
                  <div className="ns-scroll-visible h-full overflow-y-auto [scrollbar-gutter:stable]">
                    <table className="ns-data-table w-full table-fixed text-center text-sm">
                      <ScanColumns tab={tab} />
                      <tbody className="divide-y divide-[var(--ns-border)]">
                        {tab === 'locations'
                          ? visibleLocations.map((location, index) => (
                              <tr
                                key={`${location.file}-${location.start}-${index}`}
                                className="ns-table-row-hover"
                              >
                                <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                                  {location.start}-{location.end}
                                </td>
                                <td className="mono px-4 py-3 text-[var(--ns-text)]">
                                  {location.addresses.join(', ') || '-'}
                                </td>
                                <td className="mono px-4 py-3 text-[var(--ns-text)]">
                                  {location.proxyPasses.join(', ') || '-'}
                                </td>
                              </tr>
                            ))
                          : tab === 'servers'
                            ? visibleServers.map((server, index) => (
                                <tr
                                  key={`${server.file}-${server.line}-${index}`}
                                  className="ns-table-row-hover"
                                >
                                  <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                                    {server.line}
                                  </td>
                                  <td className="mono px-4 py-3 text-[var(--ns-text)]">
                                    {server.address || '-'}
                                  </td>
                                  <td className="px-4 py-3 text-[var(--ns-text)]">
                                    {server.upstream || '-'}
                                  </td>
                                  <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                                    {server.serverCount}
                                  </td>
                                </tr>
                              ))
                            : visibleMarkers.map((marker, index) => (
                                <tr
                                  key={`${marker.file}-${marker.address}-${marker.lineStart}-${index}`}
                                  className="ns-table-row-hover"
                                >
                                  <td className="mono px-4 py-3 text-[var(--ns-text)]">
                                    {marker.address}
                                  </td>
                                  <td className="px-4 py-3 text-[var(--ns-text-muted)]">
                                    {marker.lineStart}-{marker.lineEnd}
                                  </td>
                                </tr>
                              ))}
                      </tbody>
                    </table>
                  </div>
                  {visibleCounts[tab] === 0 ? (
                    <div className="pointer-events-none absolute inset-0 flex items-center justify-center text-sm text-[var(--ns-text-muted)]">
                      {counts[tab] === 0 ? scanEmptyText[tab] : '未找到匹配内容'}
                    </div>
                  ) : null}
                </div>
              </div>
            </>
          ) : (
            <ErrorBox message="解析失败" />
          )}
        </DialogBody>
        <DialogFooter>
          <Button onClick={() => onOpenChange(false)}>关闭</Button>
          <Button variant="outline" onClick={onRetry}>
            重新解析
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
