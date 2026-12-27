import { Fragment, useState } from 'react'
import {
  Button,
  StatusIndicator,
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
import type { Lesson, LessonAttemptRow } from '../lesson/types.ts'
import { useLessonAttemptsQuery } from '../lesson/useLessonQueries.ts'
import { formatDateTime, formatScore } from '../utils/format.ts'
import { LessonSteps } from './LessonSteps.tsx'

const PAGE_SIZE = 20
const COLUMNS = 7

function AttemptRow({
  activityId,
  row,
}: {
  readonly activityId: string
  readonly row: LessonAttemptRow
}) {
  const { t, locale } = useI18n()
  const [expanded, setExpanded] = useState(false)
  const { attempt, participant } = row
  const detailId = `lesson-attempt-${attempt.id}`
  const name = participant.full_name

  return (
    <Fragment>
      <TableRow>
        <TableCell>
          <p className="font-medium text-foreground">{name}</p>
          {participant.email !== undefined && (
            <p className="text-xs text-text-muted">{participant.email}</p>
          )}
        </TableCell>
        <TableCell mono>{attempt.attempt_number}</TableCell>
        <TableCell>
          <StatusIndicator
            label={t(`activity.lesson.status_${attempt.status}`)}
            tone={attempt.status === 'completed' ? 'success' : 'warning'}
          />
          <p className="mt-0.5 text-xs whitespace-nowrap text-text-muted tabular-nums">
            {formatDateTime(attempt.completed_at ?? attempt.started_at, locale)}
          </p>
        </TableCell>
        <TableCell mono>
          {formatScore(attempt.earned_points, locale)}/{formatScore(attempt.max_points, locale)}
        </TableCell>
        <TableCell mono>
          {attempt.score !== null ? formatScore(attempt.score, locale) : '–'}
        </TableCell>
        <TableCell mono>
          {row.final_score !== null ? formatScore(row.final_score, locale) : '–'}
        </TableCell>
        <TableCell className="text-end">
          <Button
            variant="ghost"
            size="sm"
            aria-expanded={expanded}
            aria-controls={expanded ? detailId : undefined}
            aria-label={`${
              expanded ? t('activity.lesson.hideSteps') : t('activity.lesson.showSteps')
            }: ${name}, ${t('activity.lesson.attemptNumber', { number: attempt.attempt_number })}`}
            onClick={() => setExpanded((open) => !open)}
          >
            {expanded ? t('activity.lesson.hideSteps') : t('activity.lesson.showSteps')}
          </Button>
        </TableCell>
      </TableRow>
      {expanded && (
        <tr id={detailId}>
          <td colSpan={COLUMNS} className="bg-bg px-4 py-4">
            <div className="max-w-prose">
              <LessonSteps activityId={activityId} attemptId={attempt.id} />
            </div>
          </td>
        </tr>
      )}
    </Fragment>
  )
}

/** Every attempt of every participant, with the grade it led to. */
export function LessonAttemptsPanel({ lesson }: { readonly lesson: Lesson }) {
  const { t, locale } = useI18n()
  const activityId = lesson.activity.id
  const [page, setPage] = useState(1)
  const query = useLessonAttemptsQuery(activityId, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
  })

  if (query.isPending) {
    return (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.lesson.attemptsLoading')}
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
  const score = (value: number | null) =>
    value === null
      ? '–'
      : `${formatScore(value, locale)} / ${formatScore(lesson.max_score, locale)}`
  const facts = [
    { label: t('activity.lesson.statParticipants'), value: String(stats.participant_count) },
    {
      label: t('activity.lesson.statCompleted'),
      value: `${stats.completed_count} / ${stats.attempt_count}`,
    },
    { label: t('activity.lesson.statAverage'), value: score(stats.average_score) },
    { label: t('activity.lesson.statHighest'), value: score(stats.highest_score) },
  ]

  return (
    <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card">
      <div className="space-y-1">
        <h2 className="font-display text-lg font-semibold text-foreground">
          {t('activity.lesson.attemptsHeading')}
        </h2>
        <p className="max-w-prose text-sm text-text-muted">
          {t('activity.lesson.attemptsDesc', {
            method: t(`activity.lesson.grading_${lesson.grading_method}`).toLowerCase(),
          })}
        </p>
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
            <TableHeaderCell>{t('activity.lesson.colParticipant')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.lesson.colAttempt')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.lesson.colStatus')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.lesson.colPoints')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.lesson.colScore')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.lesson.colFinal')}</TableHeaderCell>
            <TableHeaderCell className="text-end">
              {t('activity.lesson.colSteps')}
            </TableHeaderCell>
          </tr>
        </TableHead>
        <TableBody>
          {items.length === 0 ? (
            <TableEmpty colSpan={COLUMNS} message={t('activity.lesson.attemptsEmpty')} />
          ) : (
            items.map((row) => (
              <AttemptRow key={row.attempt.id} activityId={activityId} row={row} />
            ))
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
