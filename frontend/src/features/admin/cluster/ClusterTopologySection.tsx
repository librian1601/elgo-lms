import { Box, Cloud, HardDrive, RefreshCw } from 'lucide-react'
import { Button, Checkbox, StatusIndicator, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { formatClusterUptime } from './clusterLogic.ts'
import type { ClusterRuntime, ClusterStatusResponse } from './types.ts'

const RUNTIME_META: Readonly<Record<ClusterRuntime, { readonly labelKey: TranslationKey }>> = {
  kubernetes: { labelKey: 'admin.system.cluster.runtimeKubernetes' },
  container: { labelKey: 'admin.system.cluster.runtimeContainer' },
  bare_metal: { labelKey: 'admin.system.cluster.runtimeBareMetal' },
}

function RuntimeIcon({ runtime }: { readonly runtime: ClusterRuntime }) {
  if (runtime === 'kubernetes') {
    return <Cloud className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
  }
  if (runtime === 'container') {
    return <Box className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
  }
  return <HardDrive className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
}

export interface ClusterTopologySectionProps {
  readonly data: ClusterStatusResponse | undefined
  readonly isPending: boolean
  readonly isFetching: boolean
  readonly isError: boolean
  readonly autoRefresh: boolean
  readonly onToggleAutoRefresh: (next: boolean) => void
  readonly onRefresh: () => void
}

/** Read-only Live Cluster Topology panel for /admin/system (M6C-05). */
export function ClusterTopologySection({
  data,
  isPending,
  isFetching,
  isError,
  autoRefresh,
  onToggleAutoRefresh,
  onRefresh,
}: ClusterTopologySectionProps) {
  const { t, locale, formatDate, formatNumber } = useI18n()

  return (
    <section
      aria-labelledby="cluster-topology-heading"
      className="overflow-hidden rounded-md border border-border bg-surface shadow-card"
    >
      <div className="flex flex-col justify-between gap-3 border-b border-border px-5 py-4 lg:flex-row lg:items-center">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <h2
              id="cluster-topology-heading"
              className="text-base font-semibold text-foreground"
            >
              {t('admin.system.cluster.title')}
            </h2>
            {data !== undefined && (
              <span className="inline-flex items-center gap-1.5 text-xs font-medium text-text-muted">
                <RuntimeIcon runtime={data.runtime} />
                <span>
                  {t('admin.system.cluster.runtimeLabel')}:{' '}
                  <strong className="font-medium text-foreground">
                    {t(RUNTIME_META[data.runtime].labelKey)}
                  </strong>
                </span>
                <span aria-hidden="true">·</span>
                <span className="font-mono tabular-nums">
                  {t('admin.system.cluster.nodesCount', {
                    count: formatNumber(data.nodes.length),
                  })}
                </span>
              </span>
            )}
          </div>
          <p className="text-xs leading-relaxed text-text-muted">
            {t('admin.system.cluster.subtitle')}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-4">
          <Checkbox
            name="cluster_auto_refresh"
            label={t('admin.system.cluster.autoRefreshLabel')}
            checked={autoRefresh}
            onChange={(event) => onToggleAutoRefresh(event.target.checked)}
          />
          <Button variant="ghost" size="sm" disabled={isFetching} onClick={onRefresh}>
            <RefreshCw
              className={cn(
                'h-3.5 w-3.5',
                isFetching && 'animate-spin motion-reduce:animate-none',
              )}
              aria-hidden="true"
            />
            <span>{isFetching ? t('common.refreshing') : t('common.refresh')}</span>
          </Button>
        </div>
      </div>

      {isError ? (
        <p role="alert" className="px-5 py-4 text-sm text-danger">
          {t('admin.system.cluster.loadError')}
        </p>
      ) : isPending || data === undefined ? (
        <p aria-live="polite" className="px-5 py-4 text-sm text-text-muted">
          {t('admin.system.checking')}
        </p>
      ) : data.nodes.length === 0 ? (
        <p className="px-5 py-5 text-sm text-text-muted">
          {t('admin.system.cluster.emptyNodes')}
        </p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-start text-sm">
            <thead>
              <tr className="border-b border-border bg-surface-muted/40 text-xs font-medium text-text-muted">
                <th scope="col" className="px-5 py-2.5 text-start font-medium">
                  {t('admin.system.cluster.colNode')}
                </th>
                <th scope="col" className="px-4 py-2.5 text-start font-medium">
                  {t('admin.system.cluster.colVersionUptime')}
                </th>
                <th scope="col" className="px-4 py-2.5 text-start font-medium">
                  {t('admin.system.cluster.colStatus')}
                </th>
                <th scope="col" className="px-4 py-2.5 text-start font-medium">
                  {t('admin.system.cluster.colWebSockets')}
                </th>
                <th scope="col" className="px-5 py-2.5 text-end font-medium">
                  {t('admin.system.cluster.colHeartbeat')}
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {data.nodes.map((node) => {
                const isServing = node.node_id === data.serving_node_id
                const displayName = node.pod_name ?? node.node_id
                const draining = node.status === 'draining'
                return (
                  <tr
                    key={node.node_id}
                    className={cn(isServing && 'bg-accent-soft/35')}
                  >
                    <td className="px-5 py-3">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-mono text-xs font-medium text-foreground">
                          {displayName}
                        </span>
                        {isServing && (
                          <span className="border-s-2 border-accent ps-2 text-xs font-medium text-accent-foreground">
                            {t('admin.system.cluster.currentNode')}
                          </span>
                        )}
                      </div>
                      {node.pod_namespace !== undefined && node.pod_namespace !== '' && (
                        <p className="mt-0.5 font-mono text-xs text-text-muted">
                          {node.pod_namespace}
                        </p>
                      )}
                    </td>

                    <td className="px-4 py-3 font-mono text-xs tabular-nums">
                      <span className="block font-medium text-foreground">{node.version}</span>
                      <span className="text-text-muted">
                        {formatClusterUptime(node.uptime_seconds, locale)}
                      </span>
                    </td>

                    <td className="px-4 py-3">
                      <StatusIndicator
                        label={
                          draining
                            ? t('admin.system.cluster.statusDraining')
                            : t('admin.system.cluster.statusReady')
                        }
                        tone={draining ? 'warning' : 'success'}
                        variant="quiet"
                      />
                    </td>

                    <td className="px-4 py-3 font-mono text-xs tabular-nums">
                      <span className="block font-medium text-foreground">
                        {t('admin.system.cluster.wsTotal', {
                          total: formatNumber(node.ws_connections.total),
                        })}
                      </span>
                      <span className="text-text-muted">
                        {t('admin.system.cluster.wsBreakdown', {
                          quiz: formatNumber(node.ws_connections.quiz),
                          forum: formatNumber(node.ws_connections.forum),
                          proctor: formatNumber(node.ws_connections.proctor),
                        })}
                      </span>
                    </td>

                    <td className="px-5 py-3 text-end font-mono text-xs tabular-nums text-text-muted whitespace-nowrap">
                      {formatDate(node.last_seen_at, {
                        hour: '2-digit',
                        minute: '2-digit',
                        second: '2-digit',
                      })}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
