import { Eye, Play, Plus, RotateCcw } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import {
  Button,
  buttonClassName,
  cn,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { formatDateTime, formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuizPreviewMutations } from '../hooks/useQuizQueries.ts'
import { forgetLocalAttempt } from '../offline/examDb.ts'
import type { ExamMode, QuizDetail, QuizGradingMethod } from '../types.ts'
import { attemptRoute, formatDuration, getResultsModeLabel } from '../utils/format.ts'
import { hasRichTextContent } from '../utils/questionCategories.ts'
import { orderedSections } from '../utils/quizSections.ts'
import { quizTabRoute } from '../utils/routes.ts'
import { QuizTakerPanel } from './QuizTakerPanel.tsx'
import type { QuizWindow } from './QuizTakerPanel.tsx'

const GRADING_METHOD_KEYS: Readonly<Record<QuizGradingMethod, TranslationKey>> = {
  highest: 'quiz.gradingMethod.highest',
  average: 'quiz.gradingMethod.average',
  first: 'quiz.gradingMethod.first',
  last: 'quiz.gradingMethod.last',
}

const EXAM_MODE_KEYS: Readonly<Record<ExamMode, TranslationKey>> = {
  standard: 'quiz.examMode.standard',
  strict: 'quiz.examMode.strict',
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

function QuizFacts({ quiz, status }: { readonly quiz: QuizDetail; readonly status: string }) {
  const { t, locale, formatNumber } = useI18n()

  return (
    <dl className="grid gap-x-6 gap-y-3 rounded-md border border-border bg-surface p-5 shadow-card sm:grid-cols-2 lg:grid-cols-4">
      <Fact label={t('quiz.view.factStatus')} value={status} />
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
        label={t('quiz.view.factDuration')}
        value={
          quiz.time_limit_seconds !== undefined
            ? formatDuration(quiz.time_limit_seconds, locale)
            : t('quiz.view.noTimeLimit')
        }
      />
      <Fact
        label={t('quiz.view.factAttempts')}
        value={
          quiz.max_attempts === 0
            ? t('quiz.view.attemptsUnlimited')
            : t('quiz.view.attemptsTimes', { count: formatNumber(quiz.max_attempts) })
        }
      />
      {quiz.max_attempts !== 1 && (
        <Fact
          label={t('quiz.view.factGradingMethod')}
          value={t(GRADING_METHOD_KEYS[quiz.grading_method])}
        />
      )}
      <Fact label={t('quiz.view.factExamMode')} value={t(EXAM_MODE_KEYS[quiz.exam_mode])} />
      <Fact label={t('quiz.view.factMaxScore')} value={formatScore(quiz.max_score, locale)} mono />
      <Fact
        label={t('quiz.view.factQuestions')}
        value={t('quiz.view.questionsPoints', {
          count: formatNumber(quiz.question_count),
          points: formatScore(quiz.total_points, locale),
        })}
        mono
      />
      <Fact
        label={t('quiz.view.factResults')}
        value={getResultsModeLabel(quiz.show_results_mode, locale)}
      />
    </dl>
  )
}

/** The sub-tests the quiz is made of, and what each takes to pass. */
function QuizSections({ quiz }: { readonly quiz: QuizDetail }) {
  const { t, locale, formatNumber } = useI18n()
  const sections = orderedSections(quiz.sections)
  const thresholds = sections.some((section) => section.passing_score !== null)

  return (
    <section aria-labelledby="quiz-sections-heading" className="space-y-3">
      <h2 id="quiz-sections-heading" className="font-display text-xl font-semibold text-foreground">
        {t('quiz.sections.factTitle')}
      </h2>
      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>{t('quiz.sections.colSection')}</TableHeaderCell>
            <TableHeaderCell className="text-end">{t('quiz.sections.colQuestions')}</TableHeaderCell>
            <TableHeaderCell className="text-end">{t('quiz.sections.colMaxScore')}</TableHeaderCell>
            {thresholds && (
              <TableHeaderCell className="text-end">{t('quiz.sections.colPassing')}</TableHeaderCell>
            )}
          </TableRow>
        </TableHead>
        <TableBody>
          {sections.map((section) => (
            <TableRow key={section.id}>
              <TableCell className="min-w-40 font-medium wrap-anywhere">{section.title}</TableCell>
              <TableCell mono className="text-end">
                {formatNumber(section.question_count)}
              </TableCell>
              <TableCell mono className="text-end">
                {formatScore(section.effective_max_score, locale)}
              </TableCell>
              {thresholds && (
                <TableCell mono className="text-end">
                  {section.passing_score === null
                    ? '–'
                    : formatScore(section.passing_score, locale)}
                </TableCell>
              )}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </section>
  )
}

/** A teacher's way to sit the quiz as a student would, outside every record. */
function QuizPreviewPanel({
  quiz,
  courseId,
  now,
}: {
  readonly quiz: QuizDetail
  readonly courseId: string
  readonly now: number
}) {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const { start, discard } = useQuizPreviewMutations(quiz.id)
  const [error, setError] = useState<string | null>(null)
  const preview = quiz.preview_attempt
  const running =
    preview !== undefined &&
    preview.status === 'in_progress' &&
    (preview.deadline_at === undefined || Date.parse(preview.deadline_at) > now)
  const empty = quiz.question_count === 0
  const pending = start.isPending || discard.isPending

  const fail = (cause: unknown) =>
    setError(
      toFormError(
        cause,
        { 403: t('quiz.preview.forbidden') },
        {
          quiz_empty: t('quiz.preview.errEmpty'),
          attempt_in_progress: t('quiz.preview.errAttemptInProgress'),
          random_questions_insufficient: t('quiz.questionsTab.errRandomShortage'),
          question_removed: t('quiz.editor.questionRemoved'),
        },
        locale,
      ).message,
    )

  const open = async () => {
    setError(null)
    try {
      const attempt = await start.mutateAsync()
      await navigate(attemptRoute(courseId, quiz.id, attempt.id))
    } catch (cause: unknown) {
      fail(cause)
    }
  }

  const restart = async () => {
    setError(null)
    try {
      await discard.mutateAsync()
      if (preview !== undefined) {
        await forgetLocalAttempt(preview.id)
      }
      const attempt = await start.mutateAsync()
      await navigate(attemptRoute(courseId, quiz.id, attempt.id))
    } catch (cause: unknown) {
      fail(cause)
    }
  }

  return (
    <section
      aria-labelledby="quiz-preview-heading"
      className="space-y-3 rounded-md border border-border bg-surface p-5 shadow-card"
    >
      <div className="space-y-1">
        <h2 id="quiz-preview-heading" className="font-display text-lg font-semibold text-foreground">
          {t('quiz.preview.title')}
        </h2>
        <p className="max-w-prose text-sm text-text-muted">
          {empty
            ? t('quiz.preview.emptyNote')
            : running
              ? t('quiz.preview.runningNote')
              : t('quiz.preview.desc')}
        </p>
      </div>
      {error !== null && <ErrorNotice message={error} />}
      <div className="flex flex-wrap gap-2">
        {empty ? (
          <Link
            to={quizTabRoute(courseId, quiz.id, 'questions')}
            className={buttonClassName('primary', 'md')}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.preview.addQuestions')}</span>
          </Link>
        ) : running ? (
          <>
            <Button variant="primary" loading={start.isPending && !discard.isPending} disabled={pending} onClick={() => void open()}>
              <Play className="h-4 w-4" aria-hidden="true" />
              <span>{t('quiz.preview.resume')}</span>
            </Button>
            <Button loading={discard.isPending} disabled={pending} onClick={() => void restart()}>
              <RotateCcw className="h-4 w-4" aria-hidden="true" />
              <span>{t('quiz.preview.restart')}</span>
            </Button>
          </>
        ) : (
          <Button variant="primary" loading={pending} disabled={pending} onClick={() => void open()}>
            <Eye className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.preview.start')}</span>
          </Button>
        )}
      </div>
    </section>
  )
}

export interface QuizOverviewTabProps {
  readonly quiz: QuizDetail
  readonly courseId: string
  readonly opening: QuizWindow
  readonly status: { readonly label: string; readonly tone: StatusTone }
  readonly now: number
  readonly canPreview: boolean
  readonly showTaker: boolean
}

/** What the quiz is and when it runs, then each viewer's way into it. */
export function QuizOverviewTab({
  quiz,
  courseId,
  opening,
  status,
  now,
  canPreview,
  showTaker,
}: QuizOverviewTabProps) {
  const { t } = useI18n()

  return (
    <div className="space-y-8">
      <QuizFacts quiz={quiz} status={status.label} />
      {quiz.sections.length > 0 && <QuizSections quiz={quiz} />}

      <section aria-labelledby="instructions-heading" className="space-y-3">
        <h2 id="instructions-heading" className="font-display text-xl font-semibold text-foreground">
          {t('quiz.view.instructionsTitle')}
        </h2>
        {!hasRichTextContent(quiz.instructions) ? (
          <p className="text-sm text-text-muted">{t('quiz.view.noInstructions')}</p>
        ) : (
          <SafeContent content={quiz.instructions} format="markdown" />
        )}
      </section>

      {canPreview && <QuizPreviewPanel quiz={quiz} courseId={courseId} now={now} />}
      {showTaker && <QuizTakerPanel quiz={quiz} courseId={courseId} opening={opening} now={now} />}
    </div>
  )
}
