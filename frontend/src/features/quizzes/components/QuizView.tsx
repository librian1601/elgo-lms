import { Radio } from 'lucide-react'
import { Link } from 'react-router'
import { buttonClassName, cn, StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useEditMode } from '../../../core/editmode/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import {
  useCanGradeQuizzes,
  useCanManageQuizzes,
  useCanProctorQuizzes,
  useIsStudentOf,
} from '../../activities/hooks/useActivityPermissions.ts'
import { useNow } from '../../activities/hooks/useNow.ts'
import { formatDateTime, formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuizQuery } from '../hooks/useQuizQueries.ts'
import type { QuizDetail } from '../types.ts'
import { formatDuration, getResultsModeLabel } from '../utils/format.ts'
import { proctorQuizRoute } from '../utils/routes.ts'
import { QuizAttemptsPanel } from './QuizAttemptsPanel.tsx'
import { QuizQuestionsEditor } from './QuizQuestionsEditor.tsx'
import { QuizTakerPanel } from './QuizTakerPanel.tsx'
import type { QuizWindow } from './QuizTakerPanel.tsx'

/** The server's rule, for display: it decides again when an attempt starts. */
function quizWindow(quiz: QuizDetail, now: number): QuizWindow {
  if (quiz.open_at !== undefined && now < Date.parse(quiz.open_at)) {
    return 'upcoming'
  }
  if (quiz.close_at !== undefined && now >= Date.parse(quiz.close_at)) {
    return 'closed'
  }
  return 'open'
}

function Fact({
  label,
  value,
  mono = false,
}: {
  readonly label: string
  readonly value: string
  readonly mono?: boolean
}) {
  return (
    <div>
      <dt className="text-xs text-text-muted">{label}</dt>
      <dd className={cn('text-sm text-foreground tabular-nums', mono && 'font-mono')}>{value}</dd>
    </div>
  )
}

function QuizFacts({ quiz }: { readonly quiz: QuizDetail }) {
  const { t, locale, formatNumber } = useI18n()

  return (
    <dl className="grid gap-x-6 gap-y-3 rounded-md border border-border bg-surface p-5 shadow-card sm:grid-cols-2 lg:grid-cols-3">
      <Fact
        label={t('quiz.view.factDuration')}
        value={
          quiz.time_limit_seconds !== undefined
            ? formatDuration(quiz.time_limit_seconds, locale)
            : t('quiz.view.noTimeLimit')
        }
      />
      <Fact
        label={t('quiz.view.factQuestions')}
        value={t('quiz.view.questionsPoints', {
          count: formatNumber(quiz.question_count),
          points: formatScore(quiz.total_points, locale),
        })}
        mono
      />
      <Fact label={t('quiz.view.factMaxScore')} value={formatScore(quiz.max_score, locale)} mono />
      <Fact
        label={t('quiz.view.factOpenAt')}
        value={
          quiz.open_at !== undefined ? formatDateTime(quiz.open_at, locale) : t('quiz.view.anytime')
        }
      />
      <Fact
        label={t('quiz.view.factCloseAt')}
        value={
          quiz.close_at !== undefined
            ? formatDateTime(quiz.close_at, locale)
            : t('quiz.view.noCloseDate')
        }
      />
      <Fact
        label={t('quiz.view.factAttempts')}
        value={t('quiz.view.attemptsTimes', { count: formatNumber(quiz.max_attempts) })}
      />
      <Fact
        label={t('quiz.view.factResults')}
        value={getResultsModeLabel(quiz.show_results_mode, locale)}
      />
    </dl>
  )
}

export interface QuizViewProps {
  readonly quizId: string
  readonly courseId: string
  readonly categoryId: string | undefined
}

/** A quiz's page: the facts, then what each viewer can do with it. */
export function QuizView({ quizId, courseId, categoryId }: QuizViewProps) {
  const { t, locale } = useI18n()
  const query = useQuizQuery(quizId)
  const canManage = useCanManageQuizzes(courseId, categoryId)
  const canGrade = useCanGradeQuizzes(courseId, categoryId)
  const canProctor = useCanProctorQuizzes(courseId, categoryId)
  const isStudent = useIsStudentOf(courseId)
  const { effectiveEditMode } = useEditMode()
  const now = useNow()
  const quiz = query.data

  if (quiz === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p aria-live="polite" className="text-sm text-text-muted">
        {t('quiz.view.loading')}
      </p>
    )
  }

  const opening = quizWindow(quiz, now)
  const status: { readonly label: string; readonly tone: StatusTone } =
    quiz.question_count === 0
      ? { label: t('quiz.view.statusEmpty'), tone: 'neutral' }
      : opening === 'upcoming'
        ? { label: t('quiz.view.statusUpcoming'), tone: 'neutral' }
        : opening === 'closed'
          ? { label: t('quiz.view.statusClosed'), tone: 'neutral' }
          : { label: t('quiz.view.statusOpen'), tone: 'success' }
  // Staff who are not also students have no attempts of their own.
  const showTaker = !canGrade || isStudent || quiz.my_attempts.length > 0

  return (
    <div className="space-y-8">
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <StatusIndicator label={status.label} tone={status.tone} />
          {canProctor && (
            <Link
              to={proctorQuizRoute(courseId, quiz.id)}
              className={buttonClassName('secondary', 'sm')}
            >
              <Radio className="h-4 w-4" aria-hidden="true" />
              <span>{t('quiz.view.liveProctoring')}</span>
            </Link>
          )}
        </div>
        <QuizFacts quiz={quiz} />
      </div>

      <section aria-labelledby="instructions-heading" className="space-y-3">
        <h2 id="instructions-heading" className="font-display text-xl font-semibold text-foreground">
          {t('quiz.view.instructionsTitle')}
        </h2>
        {quiz.instructions.trim() === '' ? (
          <p className="text-sm text-text-muted">{t('quiz.view.noInstructions')}</p>
        ) : (
          <SafeContent content={quiz.instructions} format="markdown" />
        )}
      </section>

      {showTaker && <QuizTakerPanel quiz={quiz} courseId={courseId} opening={opening} now={now} />}
      {canManage && effectiveEditMode && quiz.questions !== undefined && (
        <QuizQuestionsEditor quiz={quiz} questions={quiz.questions} courseId={courseId} />
      )}
      {canGrade && <QuizAttemptsPanel quiz={quiz} />}
    </div>
  )
}
