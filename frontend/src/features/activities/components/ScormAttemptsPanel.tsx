import { Download } from 'lucide-react'
import { useState } from 'react'
import {
  Button,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { saveFile } from '../../gradebook/utils/format.ts'
import { exportScormAttemptsCsv } from '../scorm/api.ts'
import { formatDuration, progressOf } from '../scorm/scormLogic.ts'
import type { ScormAttemptRow, ScormCompletionStatus, ScormDetail } from '../scorm/types.ts'
import { useScormAttemptsQuery } from '../scorm/useScormQueries.ts'
import { formatDateTime, formatScore } from '../utils/format.ts'
import { ScormProgressStatus } from './ScormProgress.tsx'

const PAGE_SIZE = 20
const COLUMNS = 8

const completionOf = (status: ScormCompletionStatus) =>
  progressOf({ completion_status: status, success_status: 'unknown' })

function AttemptRow({ row }: { readonly row: ScormAttemptRow }) {
  const { t, locale } = useI18n()
  const { attempt, participant } = row
  const score = (value: number | null) => (value === null ? '–' : formatScore(value, locale))
  return (
    <TableRow>
      <TableCell>
        <p className="font-medium text-foreground">{participant.full_name}</p>
        {participant.email !== undefined && (
          <p className="text-xs text-text-muted">{participant.email}</p>
        )}
      </TableCell>
      <TableCell mono>{attempt.attempt_number}</TableCell>
      <TableCell>
        <ScormProgressStatus progress={completionOf(attempt.completion_status)} />
        {attempt.status === 'in_progress' && (
          <p className="mt-0.5 text-xs text-text-muted">{t('activity.scorm.stillOpen')}</p>
        )}
      </TableCell>
      <TableCell>
        {attempt.success_status === 'unknown' ? (
          '–'
        ) : (
          <ScormProgressStatus progress={attempt.success_status} />
        )}
      </TableCell>
      <TableCell mono>{score(attempt.score)}</TableCell>
      <TableCell mono>{score(row.final_score)}</TableCell>
      <TableCell className="whitespace-nowrap tabular-nums">
        {formatDuration(attempt.total_time_seconds, locale)}
      </TableCell>
      <TableCell className="whitespace-nowrap tabular-nums">
        {formatDateTime(attempt.last_accessed_at, locale)}
      </TableCell>
    </TableRow>
  )
}

function ExportButton({ activityId }: { readonly activityId: string }) {
  const { t, locale } = useI18n()
  const [exporting, setExporting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const handleExport = async () => {
    setExporting(true)
    setError(null)
    try {
      const file = await exportScormAttemptsCsv(activityId)
      saveFile(file.blob, file.filename ?? `scorm-${activityId}.csv`)
    } catch (cause: unknown) {
      setError(
        toFormError(cause, { 403: t('activity.scorm.exportForbidden') }, undefined, locale).message,
      )
    } finally {
      setExporting(false)
    }
  }

  return (
    <div className="space-y-2">
      <Button size="sm" loading={exporting} onClick={() => void handleExport()}>
        <Download className="h-4 w-4" aria-hidden="true" />
        {exporting ? t('activity.scorm.exportingCsv') : t('activity.scorm.exportCsv')}
      </Button>
      {error !== null && <ErrorNotice message={error} />}
    </div>
  )
}

/** Every attempt of every participant, with the grade it led to. */
export function ScormAttemptsPanel({ detail }: { readonly detail: ScormDetail }) {
  const { t, locale, formatNumber } = useI18n()
  const activityId = detail.activity.id
  const [page, setPage] = useState(1)
  const query = useScormAttemptsQuery(activityId, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
  })

  if (query.isPending) {
    return (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.scorm.attemptsLoading')}
      </p>
    )
  }
  if (query.isError) {
    return (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    )
  }

  const { items, total, stats } = query.data
  const facts = [
    { label: t('activity.scorm.statParticipants'), value: formatNumber(stats.participant_count) },
    { label: t('activity.scorm.statAttempts'), value: formatNumber(stats.attempt_count) },
    { label: t('activity.scorm.statCompleted'), value: formatNumber(stats.completed_count) },
  ]

  return (
    <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-1">
          <h2 className="font-display text-lg font-semibold text-foreground">
            {t('activity.scorm.attemptsHeading')}
          </h2>
          <p className="max-w-prose text-sm text-text-muted">
            {t('activity.scorm.attemptsDesc', {
              max: formatScore(detail.settings.max_score, locale),
              method: t(`activity.scorm.grading_${detail.settings.grading_method}`).toLowerCase(),
            })}
          </p>
        </div>
        <ExportButton activityId={activityId} />
      </div>

      <dl className="grid grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-4">
        {facts.map((fact) => (
          <div key={fact.label}>
            <dt className="text-xs text-text-muted">{fact.label}</dt>
            <dd className="font-mono text-sm font-medium text-foreground tabular-nums">
              {fact.value}
            </dd>
          </div>
        ))}
      </dl>

      <Table>
        <TableHead>
          <tr>
            <TableHeaderCell>{t('activity.scorm.colParticipant')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colAttempt')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colCompletion')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colSuccess')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colScore')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colFinal')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colTime')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colLastAccess')}</TableHeaderCell>
          </tr>
        </TableHead>
        <TableBody>
          {items.length === 0 ? (
            <TableEmpty colSpan={COLUMNS} message={t('activity.scorm.attemptsEmpty')} />
          ) : (
            items.map((row) => <AttemptRow key={row.attempt.id} row={row} />)
          )}
        </TableBody>
      </Table>

      <Pagination
        page={page}
        pageSize={PAGE_SIZE}
        total={total}
        busy={query.isPlaceholderData}
        onPageChange={setPage}
      />
    </section>
  )
}
