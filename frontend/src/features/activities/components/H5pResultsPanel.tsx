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
import { exportH5pResultsCsv } from '../h5p/api.ts'
import type { H5pResultRow } from '../h5p/types.ts'
import { useH5pResultsQuery } from '../h5p/useH5pQueries.ts'
import { formatDuration } from '../scorm/scormLogic.ts'
import { formatDateTime } from '../utils/format.ts'
import { H5pProgressStatus, H5pScore } from './H5pProgress.tsx'

const PAGE_SIZE = 20
const COLUMNS = 6

function ResultRow({ row }: { readonly row: H5pResultRow }) {
  const { locale, formatNumber } = useI18n()
  const { result, participant } = row
  return (
    <TableRow>
      <TableCell>
        <p className="font-medium text-foreground">{participant.full_name}</p>
        {participant.email !== undefined && (
          <p className="text-xs text-text-muted">{participant.email}</p>
        )}
      </TableCell>
      <TableCell>
        <H5pProgressStatus result={result} />
      </TableCell>
      <TableCell mono className="whitespace-nowrap">
        <H5pScore result={result} />
      </TableCell>
      <TableCell className="whitespace-nowrap tabular-nums">
        {formatDuration(result.duration_seconds, locale)}
      </TableCell>
      <TableCell mono>{formatNumber(result.statement_count)}</TableCell>
      <TableCell className="whitespace-nowrap tabular-nums">
        {result.completed_at === null ? '–' : formatDateTime(result.completed_at, locale)}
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
      const file = await exportH5pResultsCsv(activityId)
      saveFile(file.blob, file.filename ?? `h5p-${activityId}.csv`)
    } catch (cause: unknown) {
      setError(
        toFormError(cause, { 403: t('activity.h5p.exportForbidden') }, undefined, locale).message,
      )
    } finally {
      setExporting(false)
    }
  }

  return (
    <div className="space-y-2">
      <Button size="sm" loading={exporting} onClick={() => void handleExport()}>
        <Download className="h-4 w-4" aria-hidden="true" />
        {exporting ? t('activity.h5p.exportingCsv') : t('activity.h5p.exportCsv')}
      </Button>
      {error !== null && <ErrorNotice message={error} />}
    </div>
  )
}

/** The result of every participant who has worked on the content. */
export function H5pResultsPanel({ activityId }: { readonly activityId: string }) {
  const { t, locale, formatNumber } = useI18n()
  const [page, setPage] = useState(1)
  const query = useH5pResultsQuery(activityId, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
  })

  if (query.isPending) {
    return (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.h5p.resultsLoading')}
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
    { label: t('activity.h5p.statParticipants'), value: formatNumber(stats.participant_count) },
    { label: t('activity.h5p.statCompleted'), value: formatNumber(stats.completed_count) },
    { label: t('activity.h5p.statPassed'), value: formatNumber(stats.passed_count) },
  ]

  return (
    <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-1">
          <h2 className="font-display text-lg font-semibold text-foreground">
            {t('activity.h5p.resultsHeading')}
          </h2>
          <p className="max-w-prose text-sm text-text-muted">{t('activity.h5p.resultsDesc')}</p>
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
            <TableHeaderCell>{t('activity.h5p.colParticipant')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.h5p.colStatus')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.h5p.colScore')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.h5p.colDuration')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.h5p.colInteractions')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.h5p.colCompletedAt')}</TableHeaderCell>
          </tr>
        </TableHead>
        <TableBody>
          {items.length === 0 ? (
            <TableEmpty colSpan={COLUMNS} message={t('activity.h5p.resultsEmpty')} />
          ) : (
            items.map((row) => <ResultRow key={row.participant.user_id} row={row} />)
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
