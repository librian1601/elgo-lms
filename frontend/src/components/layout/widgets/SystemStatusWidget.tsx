import { RefreshCw } from 'lucide-react'
import { useHealthQuery } from '../../../api/client.ts'
import { StatusIndicator } from '../../ui/index.ts'
import { cn } from '../../ui/cn.ts'
import type { WidgetComponentProps } from '../../../core/widgets/widgetRegistry.ts'
import { formatReadableTime } from '../../../features/iam/utils/formatters.ts'

export function SystemStatusWidget(_props: WidgetComponentProps) {
  const healthQuery = useHealthQuery()
  const health = healthQuery.data

  return (
    <div aria-live="polite" className="space-y-3 text-xs">
      <div className="flex items-center justify-between gap-2">
        {healthQuery.isPending ? (
          <StatusIndicator label="Checking services…" tone="neutral" variant="quiet" />
        ) : healthQuery.isError ? (
          <StatusIndicator label="API unreachable" tone="danger" variant="badge" />
        ) : health !== undefined ? (
          <StatusIndicator
            label={health.status === 'ok' ? 'All services operational' : 'Service degraded'}
            tone={health.status === 'ok' ? 'success' : 'warning'}
            variant={health.status === 'ok' ? 'quiet' : 'badge'}
          />
        ) : null}

        <button
          type="button"
          disabled={healthQuery.isFetching}
          onClick={() => {
            void healthQuery.refetch()
          }}
          aria-label="Refresh system status"
          className="inline-flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-not-allowed disabled:opacity-50"
        >
          <RefreshCw
            className={cn(
              'h-3.5 w-3.5',
              healthQuery.isFetching && 'animate-spin motion-reduce:animate-none',
            )}
            aria-hidden="true"
          />
        </button>
      </div>

      {health !== undefined && (
        <dl className="divide-y divide-border border-t border-border">
          <div className="flex items-center justify-between py-2">
            <dt className="text-text-muted">PostgreSQL</dt>
            <dd>
              <StatusIndicator
                label={health.database === 'up' ? 'Online' : 'Offline'}
                tone={health.database === 'up' ? 'success' : 'danger'}
                variant={health.database === 'up' ? 'quiet' : 'badge'}
              />
            </dd>
          </div>
          <div className="flex items-center justify-between py-2">
            <dt className="text-text-muted">Redis</dt>
            <dd>
              <StatusIndicator
                label={health.redis === 'up' ? 'Online' : 'Offline'}
                tone={health.redis === 'up' ? 'success' : 'danger'}
                variant={health.redis === 'up' ? 'quiet' : 'badge'}
              />
            </dd>
          </div>
          <div className="flex items-center justify-between pt-2 text-text-muted">
            <dt>Last check</dt>
            <dd className="tabular-nums">
              <time dateTime={health.timestamp}>{formatReadableTime(health.timestamp)}</time>
            </dd>
          </div>
        </dl>
      )}
    </div>
  )
}
