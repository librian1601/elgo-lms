import { Cpu, Database, RefreshCw, Server } from 'lucide-react'
import { useState } from 'react'
import { useHealthQuery } from '../../../api/client.ts'
import type { DependencyStatus, HealthStatus } from '../../../api/client.ts'
import { Button, StatusIndicator, cn } from '../../../components/ui/index.ts'
import type { StatusTone, StatusVariant } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { WorkerJobsSection } from '../../completion/components/WorkerJobsSection.tsx'
import { ClusterTopologySection } from '../cluster/ClusterTopologySection.tsx'
import { HAReadinessSection } from '../cluster/HAReadinessSection.tsx'
import { useClusterStatusQuery } from '../cluster/useClusterStatusQuery.ts'

interface StatusPresentation {
  readonly labelKey: TranslationKey
  readonly tone: StatusTone
  readonly variant: StatusVariant
}

// Exhaustive: a status the contract adds fails to compile until it is mapped.
const OVERALL_STATUS: Readonly<Record<HealthStatus, StatusPresentation>> = {
  ok: { labelKey: 'admin.system.operational', tone: 'success', variant: 'quiet' },
  degraded: { labelKey: 'admin.system.degraded', tone: 'warning', variant: 'badge' },
  // Only a server in Setup Mode reports it; Live Mode never does.
  setup_required: { labelKey: 'admin.system.setupRequired', tone: 'warning', variant: 'badge' },
}

const DEPENDENCY_STATUS: Readonly<Record<DependencyStatus, StatusPresentation>> = {
  up: { labelKey: 'common.online', tone: 'success', variant: 'quiet' },
  down: { labelKey: 'common.offline', tone: 'danger', variant: 'badge' },
  unconfigured: { labelKey: 'admin.system.unconfigured', tone: 'neutral', variant: 'quiet' },
}

export function SystemHealthPage() {
  const { t, formatDate } = useI18n()
  const [autoRefreshCluster, setAutoRefreshCluster] = useState(true)
  const healthQuery = useHealthQuery()
  const clusterQuery = useClusterStatusQuery(autoRefreshCluster)
  const health = healthQuery.data

  const apiUp = !healthQuery.isPending && !healthQuery.isError && health !== undefined
  const refreshing = healthQuery.isFetching || clusterQuery.isFetching

  return (
    <div className="space-y-6">
      <header className="flex flex-col justify-between gap-4 border-b border-border pb-5 sm:flex-row sm:items-end">
        <div className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {t('admin.system.title')}
          </h1>
          <p className="max-w-2xl text-sm text-text-muted">{t('admin.system.subtitle')}</p>
        </div>

        <Button
          variant="secondary"
          disabled={refreshing}
          onClick={() => {
            void healthQuery.refetch()
            void clusterQuery.refetch()
          }}
        >
          <RefreshCw
            className={cn(
              'h-4 w-4',
              refreshing && 'animate-spin motion-reduce:animate-none',
            )}
            aria-hidden="true"
          />
          <span>{refreshing ? t('common.refreshing') : t('common.refresh')}</span>
        </Button>
      </header>

      {/* Overall health banner */}
      <section
        aria-live="polite"
        className="flex flex-col justify-between gap-4 rounded-md border border-border bg-surface p-5 shadow-card sm:flex-row sm:items-center"
      >
        <div className="space-y-1">
          <p className="text-xs font-medium text-text-muted">{t('admin.system.overallTitle')}</p>
          <div>
            {healthQuery.isPending ? (
              <StatusIndicator
                label={t('admin.system.checking')}
                tone="neutral"
                variant="quiet"
              />
            ) : healthQuery.isError ? (
              <StatusIndicator
                label={t('admin.system.unreachable')}
                tone="danger"
                variant="badge"
              />
            ) : health !== undefined ? (
              <StatusIndicator
                label={t(OVERALL_STATUS[health.status].labelKey)}
                tone={OVERALL_STATUS[health.status].tone}
                variant={OVERALL_STATUS[health.status].variant}
              />
            ) : null}
          </div>
        </div>

        {health !== undefined && (
          <div className="text-xs text-text-muted sm:text-end">
            <p>{t('admin.system.lastChecked')}</p>
            <time
              dateTime={health.timestamp}
              className="mt-0.5 block font-medium tabular-nums text-foreground"
            >
              {formatDate(health.timestamp, {
                day: 'numeric',
                month: 'short',
                year: 'numeric',
                hour: '2-digit',
                minute: '2-digit',
                second: '2-digit',
              })}
            </time>
          </div>
        )}
      </section>

      {healthQuery.isError && (
        <div
          role="alert"
          className="rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
        >
          {t('admin.system.errorBody')}
        </div>
      )}

      {/* Service dependency cards */}
      <div className="grid grid-cols-1 gap-5 md:grid-cols-3">
        <article className="flex flex-col justify-between gap-4 rounded-md border border-border bg-surface p-5 shadow-card">
          <div className="flex items-start justify-between gap-3">
            <span
              aria-hidden="true"
              className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-sm bg-activity-page-bg text-activity-page-fg"
            >
              <Server className="h-4 w-4" />
            </span>
            {healthQuery.isPending ? (
              <StatusIndicator label={t('admin.system.checking')} tone="neutral" variant="quiet" />
            ) : (
              <StatusIndicator
                label={apiUp ? t('common.online') : t('common.offline')}
                tone={apiUp ? 'success' : 'danger'}
                variant={apiUp ? 'quiet' : 'badge'}
              />
            )}
          </div>
          <div className="space-y-1">
            <h2 className="text-base font-semibold text-foreground">
              {t('admin.system.apiServer')}
            </h2>
            <p className="text-xs leading-relaxed text-text-muted">
              {t('admin.system.apiServerDesc')}
            </p>
          </div>
        </article>

        <article className="flex flex-col justify-between gap-4 rounded-md border border-border bg-surface p-5 shadow-card">
          <div className="flex items-start justify-between gap-3">
            <span
              aria-hidden="true"
              className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-sm bg-activity-resource-bg text-activity-resource-fg"
            >
              <Database className="h-4 w-4" />
            </span>
            {healthQuery.isPending ? (
              <StatusIndicator label={t('admin.system.checking')} tone="neutral" variant="quiet" />
            ) : health === undefined ? (
              <StatusIndicator label={t('common.offline')} tone="danger" variant="badge" />
            ) : (
              <StatusIndicator
                label={t(DEPENDENCY_STATUS[health.database].labelKey)}
                tone={DEPENDENCY_STATUS[health.database].tone}
                variant={DEPENDENCY_STATUS[health.database].variant}
              />
            )}
          </div>
          <div className="space-y-1">
            <h2 className="text-base font-semibold text-foreground">
              {t('admin.system.database')}
            </h2>
            <p className="text-xs leading-relaxed text-text-muted">
              {t('admin.system.databaseDesc')}
            </p>
          </div>
        </article>

        <article className="flex flex-col justify-between gap-4 rounded-md border border-border bg-surface p-5 shadow-card">
          <div className="flex items-start justify-between gap-3">
            <span
              aria-hidden="true"
              className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-sm bg-activity-assignment-bg text-activity-assignment-fg"
            >
              <Cpu className="h-4 w-4" />
            </span>
            {healthQuery.isPending ? (
              <StatusIndicator label={t('admin.system.checking')} tone="neutral" variant="quiet" />
            ) : health === undefined ? (
              <StatusIndicator label={t('common.offline')} tone="danger" variant="badge" />
            ) : (
              <StatusIndicator
                label={t(DEPENDENCY_STATUS[health.redis].labelKey)}
                tone={DEPENDENCY_STATUS[health.redis].tone}
                variant={DEPENDENCY_STATUS[health.redis].variant}
              />
            )}
          </div>
          <div className="space-y-1">
            <h2 className="text-base font-semibold text-foreground">{t('admin.system.redis')}</h2>
            <p className="text-xs leading-relaxed text-text-muted">
              {t('admin.system.redisDesc')}
            </p>
          </div>
        </article>
      </div>

      <ClusterTopologySection
        data={clusterQuery.data}
        isPending={clusterQuery.isPending}
        isFetching={clusterQuery.isFetching}
        isError={clusterQuery.isError}
        autoRefresh={autoRefreshCluster}
        onToggleAutoRefresh={setAutoRefreshCluster}
        onRefresh={() => void clusterQuery.refetch()}
      />

      <HAReadinessSection
        checks={clusterQuery.data?.ha_checks}
        isPending={clusterQuery.isPending}
        isError={clusterQuery.isError}
      />

      <WorkerJobsSection />
    </div>
  )
}
