import { CheckCircle2, Circle, RefreshCw, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Button, Input, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useCourseCompletionReportQuery } from '../hooks/useCompletionQueries.ts'

export interface CompletionReportPanelProps {
  readonly courseId: string
}

/** Lazy-loaded instructor completion matrix for CourseWorkspacePage (?tab=progress). */
export function CompletionReportPanel({ courseId }: CompletionReportPanelProps) {
  const { t, formatNumber } = useI18n()
  const reportQuery = useCourseCompletionReportQuery(courseId, true)
  const [search, setSearch] = useState('')

  const report = reportQuery.data

  const filteredStudents = useMemo(() => {
    if (report === undefined) {
      return []
    }
    const q = search.trim().toLowerCase()
    if (q === '') {
      return report.students
    }
    return report.students.filter(
      (row) =>
        row.user.full_name.toLowerCase().includes(q) ||
        row.user.username.toLowerCase().includes(q) ||
        (row.user.email !== undefined &&
          row.user.email !== null &&
          row.user.email.toLowerCase().includes(q)),
    )
  }, [report, search])

  const stats = useMemo(() => {
    if (report === undefined || report.students.length === 0) {
      return { avg: 0, fullyDone: 0 }
    }
    let totalPct = 0
    let fullyDone = 0
    for (const row of report.students) {
      totalPct += row.progress_percent
      if (row.tracked_count > 0 && row.completed_count >= row.tracked_count) {
        fullyDone++
      }
    }
    return {
      avg: Math.round(totalPct / report.students.length),
      fullyDone,
    }
  }, [report])

  if (reportQuery.isPending) {
    return (
      <p aria-live="polite" className="text-sm text-text-muted">
        {t('course.loadingProgress')}
      </p>
    )
  }

  if (reportQuery.isError || report === undefined) {
    return (
      <ErrorNotice
        message={t('completion.report.loadError')}
        onRetry={() => void reportQuery.refetch()}
      />
    )
  }

  if (!report.completion_enabled) {
    return (
      <div className="space-y-1.5 rounded-md border border-border bg-surface p-6 shadow-card">
        <h2 className="font-display text-lg font-medium text-foreground">
          {t('completion.report.disabledTitle')}
        </h2>
        <p className="max-w-prose text-sm text-text-muted">{t('completion.report.disabledBody')}</p>
      </div>
    )
  }

  if (report.activities.length === 0) {
    return (
      <div className="space-y-1.5 rounded-md border border-border bg-surface p-6 shadow-card">
        <h2 className="font-display text-lg font-medium text-foreground">
          {t('completion.report.noActivitiesTitle')}
        </h2>
        <p className="max-w-prose text-sm text-text-muted">
          {t('completion.report.noActivitiesBody')}
        </p>
      </div>
    )
  }

  return (
    <section className="overflow-hidden rounded-md border border-border bg-surface shadow-card">
      <div className="flex flex-col justify-between gap-4 border-b border-border px-5 py-5 sm:flex-row sm:items-end sm:px-6">
        <div className="space-y-1">
          <h2 className="font-display text-xl font-medium text-foreground">
            {t('completion.report.title')}
          </h2>
          <p className="max-w-prose text-sm text-text-muted">{t('completion.report.subtitle')}</p>
        </div>
        <Button
          variant="secondary"
          size="sm"
          disabled={reportQuery.isFetching}
          onClick={() => void reportQuery.refetch()}
        >
          <RefreshCw
            className={cn(
              'h-3.5 w-3.5',
              reportQuery.isFetching && 'animate-spin motion-reduce:animate-none',
            )}
            aria-hidden="true"
          />
          <span>{reportQuery.isFetching ? t('common.refreshing') : t('common.refresh')}</span>
        </Button>
      </div>

      {/* Summary metrics strip */}
      <dl className="grid grid-cols-2 divide-y divide-border border-b border-border sm:grid-cols-4 sm:divide-x sm:divide-y-0">
        <div className="px-5 py-3.5">
          <dt className="text-xs text-text-muted">{t('completion.report.summaryStudents')}</dt>
          <dd className="mt-1 font-mono text-xl font-semibold tabular-nums text-foreground">
            {formatNumber(report.students.length)}
          </dd>
        </div>
        <div className="px-5 py-3.5">
          <dt className="text-xs text-text-muted">{t('completion.report.summaryTracked')}</dt>
          <dd className="mt-1 font-mono text-xl font-semibold tabular-nums text-foreground">
            {formatNumber(report.activities.length)}
          </dd>
        </div>
        <div className="px-5 py-3.5">
          <dt className="text-xs text-text-muted">{t('completion.report.summaryAverage')}</dt>
          <dd className="mt-1 font-mono text-xl font-semibold tabular-nums text-primary">
            {formatNumber(stats.avg)}%
          </dd>
        </div>
        <div className="px-5 py-3.5">
          <dt className="text-xs text-text-muted">{t('completion.report.summaryFullyDone')}</dt>
          <dd className="mt-1 font-mono text-xl font-semibold tabular-nums text-success-foreground">
            {formatNumber(stats.fullyDone)}
          </dd>
        </div>
      </dl>

      {report.students.length === 0 ? (
        <p className="px-6 py-8 text-sm text-text-muted">{t('completion.report.noStudents')}</p>
      ) : (
        <>
          <div className="border-b border-border px-5 py-3.5 sm:px-6">
            <div className="relative max-w-sm">
              <Search
                className="pointer-events-none absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted"
                aria-hidden="true"
              />
              <Input
                aria-label={t('completion.report.searchPlaceholder')}
                placeholder={t('completion.report.searchPlaceholder')}
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                className="ps-9"
              />
            </div>
          </div>

          {filteredStudents.length === 0 ? (
            <p className="px-6 py-8 text-sm text-text-muted">
              {t('completion.report.noSearchMatch', { query: search.trim() })}
            </p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-start text-sm">
                <thead>
                  <tr className="border-b border-border bg-surface-muted/50 text-xs font-medium text-text-muted">
                    <th scope="col" className="min-w-48 px-5 py-3 text-start font-medium">
                      {t('completion.report.colStudent')}
                    </th>
                    <th scope="col" className="min-w-28 px-4 py-3 text-start font-medium">
                      {t('completion.report.colProgress')}
                    </th>
                    {report.activities.map((activity) => (
                      <th
                        key={activity.id}
                        scope="col"
                        title={activity.title}
                        className="max-w-36 min-w-24 px-3 py-3 text-center font-medium"
                      >
                        <span className="line-clamp-2 leading-snug">{activity.title}</span>
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {filteredStudents.map((row) => {
                    const pct = Math.round(row.progress_percent)
                    return (
                      <tr key={row.user.id} className="hover:bg-surface-muted/40">
                        <th scope="row" className="px-5 py-3 text-start font-normal">
                          <div className="font-medium text-foreground">{row.user.full_name}</div>
                          <div className="text-xs text-text-muted">
                            @{row.user.username}
                            {row.user.email !== undefined &&
                              row.user.email !== null &&
                              row.user.email !== '' && <> · {row.user.email}</>}
                          </div>
                        </th>
                        <td className="px-4 py-3">
                          <div className="flex items-center gap-2">
                            <span className="font-mono text-xs font-medium tabular-nums text-foreground">
                              {formatNumber(pct)}%
                            </span>
                            <span className="font-mono text-xs tabular-nums text-text-muted">
                              ({formatNumber(row.completed_count)}/{formatNumber(row.tracked_count)})
                            </span>
                          </div>
                        </td>
                        {row.completions.map((state, index) => {
                          const activity = report.activities[index]
                          const title = activity?.title ?? ''
                          const done = state.status === 'completed'
                          return (
                            <td key={state.activity_id} className="px-3 py-3 text-center">
                              <span
                                aria-label={
                                  done
                                    ? t('completion.report.statusDoneAria', {
                                        student: row.user.full_name,
                                        activity: title,
                                      })
                                    : t('completion.report.statusIncompleteAria', {
                                        student: row.user.full_name,
                                        activity: title,
                                      })
                                }
                                className="inline-flex items-center justify-center"
                              >
                                {done ? (
                                  <CheckCircle2
                                    className="h-4 w-4 text-success"
                                    aria-hidden="true"
                                  />
                                ) : (
                                  <Circle
                                    className="h-4 w-4 text-border"
                                    aria-hidden="true"
                                  />
                                )}
                              </span>
                            </td>
                          )
                        })}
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
