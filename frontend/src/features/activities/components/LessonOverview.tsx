import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import {
  Button,
  buttonClassName,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useNow } from '../hooks/useNow.ts'
import { startBlocker } from '../lesson/guards.ts'
import type { StartBlocker } from '../lesson/guards.ts'
import type { Lesson, LessonAttempt } from '../lesson/types.ts'
import { useLessonPlayMutations, useLessonQuery } from '../lesson/useLessonQueries.ts'
import { formatDateTime, formatScore, lessonAttemptRoute } from '../utils/format.ts'
import { LessonNotice } from './LessonNotice.tsx'

/** Starts or resumes an attempt and opens it. Used by the overview and the result. */
export function LessonStartButton({ lesson }: { readonly lesson: Lesson }) {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const activityId = lesson.activity.id
  const query = useLessonQuery(activityId)
  const { start } = useLessonPlayMutations(activityId)
  const [error, setError] = useState<string | null>(null)

  const handleStart = async () => {
    setError(null)
    try {
      const state = await start.mutateAsync()
      await navigate(lessonAttemptRoute(lesson.activity, state.attempt.id))
    } catch (cause: unknown) {
      setError(
        toFormError(
          cause,
          { 403: t('activity.lesson.blocked_participants_only') },
          {
            lesson_not_open: t('activity.lesson.blocked_not_open'),
            lesson_closed: t('activity.lesson.blocked_closed'),
            lesson_no_pages: t('activity.lesson.blocked_no_pages'),
            lesson_attempts_exhausted: t('activity.lesson.blocked_exhausted'),
            rate_limited: t('activity.lesson.errRateLimited'),
          },
          locale,
        ).message,
      )
      void query.refetch()
    }
  }

  return (
    <div className="space-y-3">
      {error !== null && <ErrorNotice message={error} />}
      <Button variant="primary" loading={start.isPending} onClick={() => void handleStart()}>
        {start.isPending
          ? t('activity.lesson.opening')
          : lesson.open_attempt_id !== undefined
            ? t('activity.lesson.resume')
            : lesson.attempts.length > 0
              ? t('activity.lesson.startAgain')
              : t('activity.lesson.start')}
      </Button>
    </div>
  )
}

function AttemptHistory({ lesson }: { readonly lesson: Lesson }) {
  const { t, locale } = useI18n()

  const action = (attempt: LessonAttempt) =>
    attempt.status === 'completed' ? (
      <Link
        to={lessonAttemptRoute(lesson.activity, attempt.id, lesson.allow_review)}
        aria-label={`${
          lesson.allow_review ? t('activity.lesson.review') : t('activity.lesson.viewResult')
        }: ${t('activity.lesson.attemptNumber', { number: attempt.attempt_number })}`}
        className={buttonClassName('ghost', 'sm')}
      >
        {lesson.allow_review ? t('activity.lesson.review') : t('activity.lesson.viewResult')}
      </Link>
    ) : null

  return (
    <div className="space-y-3">
      <h3 className="text-sm font-semibold text-foreground">{t('activity.lesson.historyHeading')}</h3>
      <Table>
        <TableHead>
          <tr>
            <TableHeaderCell>{t('activity.lesson.colAttempt')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.lesson.colStatus')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.lesson.colScore')}</TableHeaderCell>
            <TableHeaderCell className="text-end">{t('activity.lesson.colAction')}</TableHeaderCell>
          </tr>
        </TableHead>
        <TableBody>
          {[...lesson.attempts].reverse().map((attempt) => (
            <TableRow key={attempt.id}>
              <TableCell mono>{attempt.attempt_number}</TableCell>
              <TableCell>
                <StatusIndicator
                  label={t(`activity.lesson.status_${attempt.status}`)}
                  tone={attempt.status === 'completed' ? 'success' : 'warning'}
                />
                <p className="mt-0.5 text-xs text-text-muted tabular-nums">
                  {formatDateTime(attempt.completed_at ?? attempt.started_at, locale)}
                </p>
              </TableCell>
              <TableCell mono>
                {attempt.score !== null
                  ? `${formatScore(attempt.score, locale)} / ${formatScore(lesson.max_score, locale)}`
                  : '–'}
              </TableCell>
              <TableCell className="text-end">{action(attempt)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

/** What a participant sees first: where they stand, and the way into the lesson. */
export function LessonOverview({ lesson }: { readonly lesson: Lesson }) {
  const { t, locale } = useI18n()
  const blocker = startBlocker(lesson, useNow())
  const blockedNotices: Readonly<Record<StartBlocker, string>> = {
    not_open: t('activity.lesson.blocked_not_open'),
    closed: t('activity.lesson.blocked_closed'),
    no_pages: t('activity.lesson.blocked_no_pages'),
    exhausted: t('activity.lesson.blocked_exhausted'),
    participants_only: t('activity.lesson.blocked_participants_only'),
  }

  const facts = [
    ...(lesson.final_score !== null
      ? [
          {
            label: t('activity.lesson.finalScore'),
            value: `${formatScore(lesson.final_score, locale)} / ${formatScore(lesson.max_score, locale)}`,
          },
        ]
      : []),
    {
      label: t('activity.lesson.attemptsLeft'),
      value:
        lesson.attempts_left === null
          ? t('activity.lesson.unlimited')
          : t('activity.lesson.leftOf', {
              left: lesson.attempts_left,
              max: lesson.max_attempts ?? lesson.attempts_left,
            }),
    },
    { label: t('activity.lesson.pageTotal'), value: String(lesson.page_count) },
  ]

  return (
    <section className="space-y-5 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
      <h2 className="font-display text-lg font-semibold text-foreground">
        {t('activity.lesson.overviewHeading')}
      </h2>

      <dl className="grid grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-3">
        {facts.map((fact) => (
          <div key={fact.label}>
            <dt className="text-xs text-text-muted">{fact.label}</dt>
            <dd className="text-sm font-medium text-foreground tabular-nums">{fact.value}</dd>
          </div>
        ))}
      </dl>

      <p className="max-w-prose text-sm text-text-muted">
        {t(`activity.lesson.gradingExplain_${lesson.grading_method}`)}
      </p>

      {blocker === null ? (
        <LessonStartButton lesson={lesson} />
      ) : (
        <LessonNotice
          tone={blocker === 'not_open' || blocker === 'closed' ? 'warning' : 'neutral'}
        >
          <p>{blockedNotices[blocker]}</p>
        </LessonNotice>
      )}

      {lesson.attempts.length > 0 && <AttemptHistory lesson={lesson} />}
    </section>
  )
}
