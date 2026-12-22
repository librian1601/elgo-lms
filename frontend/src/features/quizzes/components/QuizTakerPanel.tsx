import { Maximize, Play } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { ApiError } from '../../../api/types.ts'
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
import { formatDateTime, formatScore } from '../../activities/utils/format.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useStartAttemptMutation } from '../hooks/useQuizQueries.ts'
import type { AttemptSummary, QuizDetail } from '../types.ts'
import {
  attemptRoute,
  formatDuration,
  getAttemptStatusMeta,
  isFinalStatus,
} from '../utils/format.ts'
import { enterFullscreen, exitFullscreen } from '../utils/fullscreen.ts'
import { SectionScoresLine } from './SectionScores.tsx'

export type QuizWindow = 'upcoming' | 'open' | 'closed'

function isRunning(attempt: AttemptSummary, now: number): boolean {
  return (
    attempt.status === 'in_progress' &&
    (attempt.deadline_at === undefined || Date.parse(attempt.deadline_at) > now)
  )
}

export interface QuizTakerPanelProps {
  readonly quiz: QuizDetail
  readonly courseId: string
  readonly opening: QuizWindow
  readonly now: number
}

/** A student's side of a quiz: start or resume, and earlier attempts. */
export function QuizTakerPanel({ quiz, courseId, opening, now }: QuizTakerPanelProps) {
  const { t, locale, formatNumber } = useI18n()
  const navigate = useNavigate()
  const start = useStartAttemptMutation(quiz.id)
  const [confirming, setConfirming] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const attempts = [...quiz.my_attempts].sort((a, b) => b.attempt_number - a.attempt_number)
  const running = attempts.find((attempt) => isRunning(attempt, now))
  // The server counts the participant's own attempts; previews are not among them.
  const used = attempts.length
  const unlimited = quiz.max_attempts === 0
  const left = Math.max(0, quiz.max_attempts - used)
  // A strict exam asks for fullscreen from the very click that opens it.
  const strict = quiz.exam_mode === 'strict'

  const startErrorsByStatus: Readonly<Record<number, string>> = {
    403: t('quiz.taker.err403'),
  }
  const startErrorsByCode: Readonly<Record<string, string>> = {
    quiz_not_open: t('quiz.taker.errNotOpen'),
    quiz_closed: t('quiz.taker.errClosed'),
    no_attempts_left: t('quiz.taker.errNoAttempts'),
    quiz_empty: t('quiz.taker.errEmpty'),
    attempt_closed: t('quiz.taker.errAttemptClosed'),
    preview_in_progress: t('quiz.taker.errPreviewInProgress'),
  }

  let blocker: string | null = null
  if (running === undefined) {
    if (quiz.question_count === 0) {
      blocker = t('quiz.taker.blockerEmpty')
    } else if (opening === 'upcoming' && quiz.open_at !== undefined) {
      blocker = t('quiz.taker.blockerUpcoming', { date: formatDateTime(quiz.open_at, locale) })
    } else if (opening === 'closed') {
      blocker = t('quiz.taker.blockerClosed')
    } else if (!unlimited && used >= quiz.max_attempts) {
      blocker = t('quiz.taker.blockerExhausted')
    }
  }

  const scoreText = (attempt: AttemptSummary): string => {
    if (attempt.score !== undefined) {
      return `${formatScore(attempt.score, locale)} / ${formatScore(attempt.max_score, locale)}`
    }
    if (attempt.status === 'grading') {
      return t('quiz.taker.scoreAwaitingEssay')
    }
    return isFinalStatus(attempt.status) ? t('quiz.taker.scoreHidden') : '–'
  }

  /**
   * The server resumes an open attempt rather than starting another. Runs
   * from a click: for a strict exam, fullscreen is asked for before anything
   * is awaited, while the click still counts as a user gesture. A refusal is
   * harmless: the exam page asks again.
   */
  const enter = async () => {
    const fullscreen = strict ? enterFullscreen() : null
    try {
      const attempt = await start.mutateAsync()
      await navigate(attemptRoute(courseId, quiz.id, attempt.id))
    } catch (cause: unknown) {
      if (!(cause instanceof ApiError) && running !== undefined) {
        // Offline: the exam page carries on from what this device saved.
        await navigate(attemptRoute(courseId, quiz.id, running.id))
        return
      }
      // No exam to show: do not leave the quiz page in fullscreen.
      if (fullscreen !== null) {
        await fullscreen
        await exitFullscreen()
      }
      throw cause
    }
  }

  const resume = async () => {
    setError(null)
    try {
      await enter()
    } catch (cause: unknown) {
      setError(toFormError(cause, startErrorsByStatus, startErrorsByCode, locale).message)
    }
  }

  return (
    <section aria-labelledby="attempt-heading" className="space-y-4 border-t border-border pt-6">
      <div className="space-y-1">
        <h2 id="attempt-heading" className="font-display text-xl font-semibold text-foreground">
          {t('quiz.taker.title')}
        </h2>
        <p className="text-sm text-text-muted">
          {running !== undefined
            ? t('quiz.taker.runningNote')
            : (blocker ??
              (unlimited
                ? t('quiz.taker.attemptsUnlimited')
                : t('quiz.taker.attemptsLeft', {
                    left: formatNumber(left),
                    max: formatNumber(quiz.max_attempts),
                  })))}
        </p>
      </div>

      {error !== null && <ErrorNotice message={error} />}

      {strict && (running !== undefined || blocker === null) && (
        <p
          role="note"
          className="flex max-w-prose items-start gap-2.5 border-s-2 border-accent bg-accent-soft px-4 py-3 text-sm text-accent-foreground"
        >
          <Maximize className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{t('quiz.taker.strictNotice')}</span>
        </p>
      )}

      {running !== undefined ? (
        <Button variant="primary" loading={start.isPending} onClick={() => void resume()}>
          <Play className="h-4 w-4" aria-hidden="true" />
          <span>{start.isPending ? t('quiz.taker.openingExam') : t('quiz.taker.resumeExam')}</span>
        </Button>
      ) : (
        blocker === null && (
          <Button variant="primary" onClick={() => setConfirming(true)}>
            <Play className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.taker.startExam')}</span>
          </Button>
        )
      )}

      {attempts.length > 0 && (
        <div className="space-y-2 pt-2">
          <h3 className="text-sm font-medium text-foreground">{t('quiz.taker.historyTitle')}</h3>
          <Table>
            <TableHead>
              <TableRow>
                <TableHeaderCell>{t('quiz.taker.colAttempt')}</TableHeaderCell>
                <TableHeaderCell>{t('quiz.taker.colStarted')}</TableHeaderCell>
                <TableHeaderCell>{t('quiz.taker.colStatus')}</TableHeaderCell>
                <TableHeaderCell>{t('quiz.taker.colScore')}</TableHeaderCell>
                <TableHeaderCell className="text-end">{t('quiz.taker.colAction')}</TableHeaderCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {attempts.map((attempt) => {
                const status = getAttemptStatusMeta(attempt.status, locale)
                const live = isRunning(attempt, now)
                return (
                  <TableRow key={attempt.id}>
                    <TableCell mono>
                      {t('quiz.attemptNumber', { number: attempt.attempt_number })}
                    </TableCell>
                    <TableCell className="text-xs whitespace-nowrap text-text-muted tabular-nums">
                      {formatDateTime(attempt.started_at, locale)}
                    </TableCell>
                    <TableCell>
                      <StatusIndicator label={status.label} tone={status.tone} />
                    </TableCell>
                    <TableCell
                      mono={attempt.score !== undefined}
                      className="whitespace-nowrap"
                      data-score={attempt.score}
                    >
                      {scoreText(attempt)}
                      <SectionScoresLine attempt={attempt} />
                    </TableCell>
                    <TableCell className="text-end">
                      {!live && (
                        <Link
                          to={attemptRoute(courseId, quiz.id, attempt.id)}
                          aria-label={t('quiz.taker.viewResultAria', {
                            number: attempt.attempt_number,
                          })}
                          className={buttonClassName('ghost', 'sm')}
                        >
                          {t('quiz.taker.viewResult')}
                        </Link>
                      )}
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </div>
      )}

      {confirming && (
        <ConfirmDialog
          title={t('quiz.taker.confirmTitle')}
          confirmLabel={t('quiz.taker.confirmSubmit')}
          pendingLabel={t('quiz.taker.confirmPending')}
          tone="primary"
          errorByStatus={startErrorsByStatus}
          errorByCode={startErrorsByCode}
          onConfirm={enter}
          onClose={() => setConfirming(false)}
        >
          <p>
            {quiz.time_limit_seconds !== undefined
              ? t('quiz.taker.confirmTimedBody', {
                  duration: formatDuration(quiz.time_limit_seconds, locale),
                })
              : t('quiz.taker.confirmUntimedBody')}
          </p>
          {strict && <p>{t('quiz.taker.confirmStrictBody')}</p>}
          <p className="text-text-muted">
            {unlimited
              ? t('quiz.taker.confirmAttemptNoteUnlimited', { next: formatNumber(used + 1) })
              : t('quiz.taker.confirmAttemptNote', {
                  next: formatNumber(used + 1),
                  max: formatNumber(quiz.max_attempts),
                })}
          </p>
        </ConfirmDialog>
      )}
    </section>
  )
}
