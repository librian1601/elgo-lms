import { RefreshCw } from 'lucide-react'
import { Button, StatusIndicator, cn } from '../../../components/ui/index.ts'
import type { StatusTone, StatusVariant } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { useAdminJobsQuery } from '../hooks/useCompletionQueries.ts'
import type { BackgroundJobStatus } from '../types.ts'

const JOB_STATUS_META: Readonly<
  Record<
    BackgroundJobStatus,
    { readonly key: TranslationKey; readonly tone: StatusTone; readonly variant: StatusVariant }
  >
> = {
  queued: { key: 'jobs.statusQueued', tone: 'neutral', variant: 'quiet' },
  running: { key: 'jobs.statusRunning', tone: 'warning', variant: 'badge' },
  completed: { key: 'jobs.statusCompleted', tone: 'success', variant: 'quiet' },
  failed: { key: 'jobs.statusFailed', tone: 'danger', variant: 'badge' },
}

const JOB_TYPE_KEYS: Readonly<Record<string, TranslationKey>> = {
  'iam.user_import': 'jobs.typeUserImport',
  'cohort.sync': 'jobs.typeCohortSync',
  'storage.orphan_cleanup': 'jobs.typeOrphanCleanup',
}

/** Lightweight Redis background worker queue monitor for /admin/system. */
export function WorkerJobsSection() {
  const { t, formatDate, formatNumber } = useI18n()
  const jobsQuery = useAdminJobsQuery({ limit: 8, offset: 0 }, true)
  const data = jobsQuery.data

  return (
    <section className="overflow-hidden rounded-md border border-border bg-surface shadow-card">
      <div className="flex flex-col justify-between gap-3 border-b border-border px-5 py-4 sm:flex-row sm:items-center">
        <div className="space-y-0.5">
          <h2 className="text-base font-semibold text-foreground">{t('jobs.sectionTitle')}</h2>
          <p className="text-xs leading-relaxed text-text-muted">{t('jobs.sectionDesc')}</p>
        </div>
        <Button
          variant="ghost"
          size="sm"
          disabled={jobsQuery.isFetching}
          onClick={() => void jobsQuery.refetch()}
        >
          <RefreshCw
            className={cn(
              'h-3.5 w-3.5',
              jobsQuery.isFetching && 'animate-spin motion-reduce:animate-none',
            )}
            aria-hidden="true"
          />
          <span>{jobsQuery.isFetching ? t('common.refreshing') : t('common.refresh')}</span>
        </Button>
      </div>

      {jobsQuery.isError ? (
        <p role="alert" className="px-5 py-4 text-sm text-danger">
          {t('jobs.loadError')}
        </p>
      ) : data === undefined ? (
        <p aria-live="polite" className="px-5 py-4 text-sm text-text-muted">
          {t('admin.system.checking')}
        </p>
      ) : (
        <>
          <dl className="grid grid-cols-2 divide-y divide-border border-b border-border sm:grid-cols-4 sm:divide-x sm:divide-y-0">
            <div className="px-5 py-3">
              <dt className="text-xs text-text-muted">{t('jobs.countQueued')}</dt>
              <dd className="mt-0.5 font-mono text-lg font-semibold tabular-nums text-foreground">
                {formatNumber(data.counts.queued)}
              </dd>
            </div>
            <div className="px-5 py-3">
              <dt className="text-xs text-text-muted">{t('jobs.countRunning')}</dt>
              <dd className="mt-0.5 font-mono text-lg font-semibold tabular-nums text-warning-foreground">
                {formatNumber(data.counts.running)}
              </dd>
            </div>
            <div className="px-5 py-3">
              <dt className="text-xs text-text-muted">{t('jobs.countCompleted')}</dt>
              <dd className="mt-0.5 font-mono text-lg font-semibold tabular-nums text-success-foreground">
                {formatNumber(data.counts.completed)}
              </dd>
            </div>
            <div className="px-5 py-3">
              <dt className="text-xs text-text-muted">{t('jobs.countFailed')}</dt>
              <dd className="mt-0.5 font-mono text-lg font-semibold tabular-nums text-danger">
                {formatNumber(data.counts.failed)}
              </dd>
            </div>
          </dl>

          {data.items.length === 0 ? (
            <p className="px-5 py-5 text-sm text-text-muted">{t('jobs.empty')}</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-start text-sm">
                <thead>
                  <tr className="border-b border-border bg-surface-muted/40 text-xs font-medium text-text-muted">
                    <th scope="col" className="px-5 py-2.5 text-start font-medium">
                      {t('jobs.colType')}
                    </th>
                    <th scope="col" className="px-4 py-2.5 text-start font-medium">
                      {t('jobs.colStatus')}
                    </th>
                    <th scope="col" className="px-4 py-2.5 text-start font-medium">
                      {t('jobs.colAttempts')}
                    </th>
                    <th scope="col" className="px-5 py-2.5 text-end font-medium">
                      {t('jobs.colUpdated')}
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {data.items.map((job) => {
                    const statusMeta = JOB_STATUS_META[job.status]
                    const typeKey = JOB_TYPE_KEYS[job.job_type]
                    return (
                      <tr key={job.id}>
                        <td className="px-5 py-2.5 font-medium text-foreground">
                          <div>{typeKey !== undefined ? t(typeKey) : job.job_type}</div>
                          {job.error_message !== undefined &&
                            job.error_message !== null &&
                            job.error_message !== '' && (
                              <p className="mt-0.5 max-w-md truncate text-xs text-danger">
                                {job.error_message}
                              </p>
                            )}
                        </td>
                        <td className="px-4 py-2.5">
                          <StatusIndicator
                            label={t(statusMeta.key)}
                            tone={statusMeta.tone}
                            variant={statusMeta.variant}
                          />
                        </td>
                        <td className="px-4 py-2.5 font-mono text-xs tabular-nums text-text-muted">
                          {formatNumber(job.attempts)}/{formatNumber(job.max_attempts)}
                        </td>
                        <td className="px-5 py-2.5 text-end font-mono text-xs tabular-nums text-text-muted">
                          {formatDate(job.updated_at, {
                            day: 'numeric',
                            month: 'short',
                            hour: '2-digit',
                            minute: '2-digit',
                          })}
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </section>
  )
}
