import type { OperationItem } from '@/lib/api';
import { AppTooltip } from '@/components/feedback/app-tooltip';
import { NginxResultBadge, ResultBadge, VerifyResultBadge } from '@/components/status';
import { verifyTooltip } from '@/lib/operation';

const columnWidths = ['w-[17%]', 'w-[18%]', 'w-[10%]', 'w-[15%]', 'w-[14%]', 'w-[26%]'];

export function OperationProgressTable({
  items,
  emptyText = '等待执行结果',
}: {
  items: OperationItem[];
  emptyText?: string;
}) {
  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border border-[var(--ns-border)]">
      <div className="bg-[var(--ns-table-head-bg)] pr-2.5">
        <table className="ns-progress-table w-full table-fixed text-center text-sm">
          <colgroup>
            {columnWidths.map((width, index) => (
              <col key={index} className={width} />
            ))}
          </colgroup>
          <thead className="text-xs uppercase tracking-wide text-[var(--ns-text-muted)]">
            <tr>
              <th className="px-4 py-2 font-medium">服务</th>
              <th className="px-4 py-2 font-medium">地址</th>
              <th className="px-4 py-2 font-medium">结果</th>
              <th className="px-4 py-2 font-medium">nginx</th>
              <th className="px-4 py-2 font-medium">日志检查</th>
              <th className="px-4 py-2 font-medium">说明</th>
            </tr>
          </thead>
        </table>
      </div>
      <div className="ns-scroll-visible min-h-0 flex-1 overflow-y-auto [scrollbar-gutter:stable]">
        {items.length === 0 ? (
          <div className="flex h-full items-center justify-center px-4 text-center text-sm text-[var(--ns-text-muted)]">
            {emptyText}
          </div>
        ) : (
          <table className="ns-progress-table w-full table-fixed text-center text-sm">
            <colgroup>
              {columnWidths.map((width, index) => (
                <col key={index} className={width} />
              ))}
            </colgroup>
            <tbody className="divide-y divide-[var(--ns-border)]">
              {items.map(item => (
                <tr key={item.id}>
                  <td className="px-4 py-2">
                    <AppTooltip
                      label={item.serviceName}
                      wrap
                      wrapAlign="center"
                      alignText="center"
                      maxWidth={360}
                      className="block"
                    >
                      <span className="mono mx-auto block max-w-full truncate text-sm text-[var(--ns-text)]">
                        {item.serviceName}
                      </span>
                    </AppTooltip>
                  </td>
                  <td className="px-4 py-2">
                    <AppTooltip
                      label={`${item.ip}:${item.port}`}
                      wrap
                      wrapAlign="center"
                      alignText="center"
                      maxWidth={260}
                      className="block"
                    >
                      <span className="mono mx-auto block max-w-full truncate text-sm text-[var(--ns-text)]">
                        {item.ip}:{item.port}
                      </span>
                    </AppTooltip>
                  </td>
                  <td className="px-4 py-2">
                    <ResultBadge result={item.result} />
                  </td>
                  <td className="px-4 py-2">
                    {item.nginxResults?.length > 1 ? (
                      <div className="mx-auto flex w-full max-w-full flex-col items-center gap-1">
                        {item.nginxResults.map(result => (
                          <div
                            key={result.targetId}
                            className="flex w-full min-w-0 max-w-full items-center justify-center gap-1.5"
                          >
                            <AppTooltip
                              label={result.targetName}
                              wrap
                              wrapAlign="center"
                              alignText="center"
                              maxWidth={360}
                              className="min-w-0"
                            >
                              <span className="block cursor-help truncate text-[11px] text-[var(--ns-text-muted)]">
                                {result.targetName}
                              </span>
                            </AppTooltip>
                            <NginxResultBadge result={result.result} shape="rect" />
                          </div>
                        ))}
                      </div>
                    ) : (
                      <NginxResultBadge result={item.nginxResult} shape="rect" />
                    )}
                  </td>
                  <td className="px-4 py-2">
                    {item.verifyResult || item.result === 'success' ? (
                      <AppTooltip
                        label={verifyTooltip(item)}
                        wrap
                        wrapAlign="center"
                        alignText="center"
                        maxWidth={360}
                        maxHeight={200}
                        className="block"
                      >
                        <span className="inline-flex justify-center">
                          <VerifyResultBadge result={item.verifyResult ?? ''} shape="rect" />
                        </span>
                      </AppTooltip>
                    ) : (
                      <span className="text-sm text-[var(--ns-text-muted)]">-</span>
                    )}
                  </td>
                  <td className="px-4 py-2">
                    <AppTooltip
                      label={item.message || '-'}
                      wrap
                      wrapAlign="center"
                      alignText="center"
                      maxWidth={420}
                      maxHeight={200}
                      className="block"
                    >
                      <span className="mx-auto block max-w-full truncate text-sm text-[var(--ns-text)]">
                        {item.message || '-'}
                      </span>
                    </AppTooltip>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}
