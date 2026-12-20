import { RefreshCw } from 'lucide-react'
import { useHealthQuery } from '../../../api/client.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { StatusIndicator } from '../../ui/index.ts'
import { cn } from '../../ui/cn.ts'
import type { WidgetComponentProps } from '../../../core/widgets/widgetRegistry.ts'

const TIME_FORMAT_OPTIONS: Intl.DateTimeFormatOptions = {
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false,
}

export function SystemStatusWidget(_props: WidgetComponentProps) {
  const { t, formatDate } = useI18n()
  const healthQuery = useHealthQuery()
  const health = healthQuery.data

  return (
    <div aria-live="polite" className="space-y-3 text-xs">
      <div className="flex items-center justify-between gap-2">
        {healthQuery.isPending ? (
          <StatusIndicator label={t('admin.system.checking')} tone="neutral" variant="quiet" />
        ) : healthQuery.isError ? (
          <StatusIndicator label={t('admin.system.unreachable')} tone="danger" variant="badge" />
        ) : health !== undefined ? (
          <StatusIndicator
            label={
              health.status === 'ok'
                ? t('admin.system.operational')
                : t('admin.system.degraded')
            }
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
          aria-label={t('widgets.refreshStatus')}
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
            <dt className="text-text-muted">{t('admin.system.database')}</dt>
            <dd>
              <StatusIndicator
                label={health.database === 'up' ? t('common.online') : t('common.offline')}
                tone={health.database === 'up' ? 'success' : 'danger'}
                variant={health.database === 'up' ? 'quiet' : 'badge'}
              />
            </dd>
          </div>
          <div className="flex items-center justify-between py-2">
            <dt className="text-text-muted">{t('admin.system.redis')}</dt>
            <dd>
              <StatusIndicator
                label={health.redis === 'up' ? t('common.online') : t('common.offline')}
                tone={health.redis === 'up' ? 'success' : 'danger'}
                variant={health.redis === 'up' ? 'quiet' : 'badge'}
              />
            </dd>
          </div>
          <div className="flex items-center justify-between pt-2 text-text-muted">
            <dt>{t('widgets.lastCheck')}</dt>
            <dd className="tabular-nums">
              <time dateTime={health.timestamp}>
                {formatDate(health.timestamp, TIME_FORMAT_OPTIONS)}
              </time>
            </dd>
          </div>
        </dl>
      )}
    </div>
  )
}
