import { CheckCircle2, Eye, EyeOff, RotateCcw, X } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Navigate, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { Button, cn, StatusIndicator } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { courseRoute } from '../../courses/utils/routes.ts'
import { AnswerKeyText } from '../components/AnswerSummary.tsx'
import { AnswerControls } from '../components/exam/AnswerControls.tsx'
import { useQuestionQuery } from '../hooks/useQuizQueries.ts'
import type { AnswerPayload, Question } from '../types.ts'
import { getQuestionKindLabel } from '../utils/format.ts'
import { hasRichTextContent } from '../utils/questionCategories.ts'
import { evaluatePreviewAnswer, toPreviewAttemptQuestion } from '../utils/questionPreview.ts'
import type { PreviewEvaluation } from '../utils/questionPreview.ts'
import { previewQuestionRoute, QUESTIONS_TAB } from '../utils/routes.ts'

function EvaluationBanner({
  evaluation,
}: {
  readonly evaluation: PreviewEvaluation
}) {
  const { t, locale } = useI18n()

  const toneClass =
    evaluation.status === 'correct'
      ? 'border-success bg-success-soft text-success-foreground'
      : evaluation.status === 'partial'
        ? 'border-warning bg-warning-soft text-warning-foreground'
        : evaluation.status === 'incorrect'
          ? 'border-danger bg-danger-soft text-danger'
          : 'border-border bg-surface-muted text-foreground'

  const label =
    evaluation.status === 'correct'
      ? t('quiz.questionPreview.resultCorrect')
      : evaluation.status === 'partial'
        ? t('quiz.questionPreview.resultPartial')
        : evaluation.status === 'incorrect'
          ? t('quiz.questionPreview.resultIncorrect')
          : evaluation.status === 'manual'
            ? t('quiz.questionPreview.resultManual')
            : t('quiz.questionPreview.resultUnanswered')

  return (
    <div
      role="status"
      aria-live="polite"
      className={cn('flex flex-wrap items-baseline justify-between gap-2 border-s-2 px-4 py-3 text-sm', toneClass)}
    >
      <span className="font-medium">{label}</span>
      {evaluation.status !== 'manual' && evaluation.status !== 'unanswered' && (
        <span className="font-mono text-xs tabular-nums">
          {t('quiz.questionPreview.pointsEarned', {
            earned: formatScore(evaluation.earnedPoints, locale),
            total: formatScore(evaluation.maxPoints, locale),
          })}
        </span>
      )}
    </div>
  )
}

function QuestionPreviewBody({
  question,
  courseTitle,
  onCloseWindow,
}: {
  readonly question: Question
  readonly courseTitle: string
  readonly onCloseWindow: () => void
}) {
  const { t, locale } = useI18n()
  const [answer, setAnswer] = useState<AnswerPayload | undefined>(undefined)
  const [checked, setChecked] = useState(false)
  const [showKey, setShowKey] = useState(false)

  const attemptQuestion = useMemo(() => toPreviewAttemptQuestion(question), [question])
  const evaluation = useMemo(
    () => (checked ? evaluatePreviewAnswer(question, answer) : null),
    [answer, checked, question],
  )

  const hasExplanation = hasRichTextContent(question.payload.explanation ?? '')
  const hasGuidance = hasRichTextContent(question.payload.guidance ?? '')
  const hasRubric = hasRichTextContent(question.payload.rubric ?? '')
  const hasAnyKeyContent =
    question.kind !== 'essay' || hasExplanation || hasGuidance || hasRubric

  const handleAnswerChange = (next: AnswerPayload) => {
    setAnswer(next)
    if (checked) {
      setChecked(false)
    }
  }

  const handleCheck = () => {
    setChecked(true)
    setShowKey(true)
  }

  const handleReset = () => {
    setAnswer(undefined)
    setChecked(false)
  }

  const hasLocalInput =
    answer !== undefined &&
    (answer.option_id !== undefined ||
      (answer.option_ids !== undefined && answer.option_ids.length > 0) ||
      answer.value !== undefined ||
      (answer.text !== undefined && answer.text !== ''))

  return (
    <div className="min-h-svh bg-bg text-foreground">
      <a
        href="#preview-main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:start-3 focus:z-50 focus:rounded-sm focus:bg-primary focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground"
      >
        {t('exam.skipToQuestion')}
      </a>

      <header className="sticky top-0 z-20 border-b border-border bg-surface/95 backdrop-blur-xs">
        <div className="mx-auto flex max-w-3xl items-center justify-between gap-4 px-5 py-3 sm:px-8">
          <div className="min-w-0 space-y-0.5">
            <div className="flex flex-wrap items-center gap-2.5">
              <StatusIndicator label={t('quiz.questionPreview.badge')} tone="neutral" />
              <span className="truncate text-xs text-text-muted">
                {getQuestionKindLabel(question.kind, locale)} ·{' '}
                <span className="font-mono tabular-nums">
                  {formatScore(question.default_points, locale)} {t('quiz.pointsUnit')}
                </span>
              </span>
            </div>
            <h1 className="truncate font-display text-lg font-medium text-foreground">
              {courseTitle}
            </h1>
          </div>

          <Button variant="secondary" size="sm" onClick={onCloseWindow} className="shrink-0">
            <X className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.questionPreview.closeWindow')}</span>
          </Button>
        </div>
      </header>

      <main id="preview-main" className="mx-auto w-full max-w-3xl space-y-6 px-5 py-8 sm:px-8 sm:py-10">
        <section
          aria-labelledby="preview-question-heading"
          className="space-y-6 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8"
        >
          <header className="space-y-1.5 border-b border-border pb-4">
            <h2
              id="preview-question-heading"
              className="font-display text-2xl font-medium text-foreground"
            >
              {t('quiz.questionNumber', { number: 1 })}
            </h2>
            <p className="text-sm text-text-muted">
              {t('exam.questionMeta', {
                kind: getQuestionKindLabel(question.kind, locale),
                points: formatScore(question.default_points, locale),
              })}
            </p>
          </header>

          <SafeContent
            content={question.prompt}
            format="markdown"
            className="text-base leading-relaxed text-foreground"
          />

          <AnswerControls
            question={attemptQuestion}
            number={1}
            answer={answer}
            disabled={false}
            onChange={handleAnswerChange}
          />

          {evaluation !== null && <EvaluationBanner evaluation={evaluation} />}

          <div className="space-y-3 border-t border-border pt-4">
            <p className="text-xs text-text-muted">{t('quiz.questionPreview.tryHint')}</p>
            <div className="flex flex-wrap items-center gap-2.5">
              <Button variant="primary" size="sm" onClick={handleCheck}>
                <CheckCircle2 className="h-4 w-4" aria-hidden="true" />
                <span>{t('quiz.questionPreview.checkAnswer')}</span>
              </Button>
              <Button
                variant="secondary"
                size="sm"
                aria-expanded={showKey}
                onClick={() => setShowKey((current) => !current)}
              >
                {showKey ? (
                  <EyeOff className="h-4 w-4" aria-hidden="true" />
                ) : (
                  <Eye className="h-4 w-4" aria-hidden="true" />
                )}
                <span>
                  {showKey
                    ? t('quiz.questionPreview.hideKey')
                    : t('quiz.questionPreview.showKey')}
                </span>
              </Button>
              {(hasLocalInput || checked) && (
                <Button variant="ghost" size="sm" onClick={handleReset}>
                  <RotateCcw className="h-4 w-4" aria-hidden="true" />
                  <span>{t('quiz.questionPreview.resetAnswer')}</span>
                </Button>
              )}
            </div>
          </div>
        </section>

        {showKey && (
          <section
            aria-labelledby="preview-key-heading"
            className="space-y-5 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8"
          >
            <h2
              id="preview-key-heading"
              className="border-b border-border pb-3 font-display text-lg font-medium text-foreground"
            >
              {t('quiz.questionPreview.keySectionTitle')}
            </h2>

            {!hasAnyKeyContent ? (
              <p className="text-sm text-text-muted">{t('quiz.questionPreview.noKeyDetails')}</p>
            ) : (
              <div className="space-y-5">
                {question.kind !== 'essay' && (
                  <AnswerKeyText
                    question={attemptQuestion}
                    answerKey={question.payload}
                    answer={answer}
                  />
                )}

                {hasExplanation && (
                  <div className="space-y-1.5 border-t border-border pt-4 first:border-t-0 first:pt-0">
                    <h3 className="text-xs font-medium text-text-muted">
                      {t('quiz.questionPreview.explanationTitle')}
                    </h3>
                    <SafeContent
                      content={question.payload.explanation ?? ''}
                      format="markdown"
                      className="text-sm leading-relaxed text-foreground"
                    />
                  </div>
                )}

                {question.kind === 'essay' && hasGuidance && (
                  <div className="space-y-1.5 border-t border-border pt-4 first:border-t-0 first:pt-0">
                    <h3 className="text-xs font-medium text-text-muted">
                      {t('quiz.questionPreview.guidanceTitle')}
                    </h3>
                    <SafeContent
                      content={question.payload.guidance ?? ''}
                      format="markdown"
                      className="text-sm leading-relaxed text-foreground"
                    />
                  </div>
                )}

                {question.kind === 'essay' && hasRubric && (
                  <div className="space-y-1.5 border-t border-border pt-4 first:border-t-0 first:pt-0">
                    <h3 className="text-xs font-medium text-text-muted">
                      {t('quiz.questionPreview.rubricTitle')}
                    </h3>
                    <SafeContent
                      content={question.payload.rubric ?? ''}
                      format="markdown"
                      className="text-sm leading-relaxed text-foreground"
                    />
                  </div>
                )}
              </div>
            )}
          </section>
        )}
      </main>
    </div>
  )
}

/**
 * Exam-style single-question preview screen opened in a new tab/window:
 * `/courses/:courseId/questions/:questionId/preview`.
 * Sits outside AppShell so teachers see the clean exam canvas directly.
 */
export function QuestionPreviewPage() {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const { courseId = '', questionId = '' } = useParams()

  const access = useTeachingCourse(courseId, 'quiz:manage', t('quiz.bank.forbidden'))
  const query = useQuestionQuery(
    questionId,
    questionId !== '' && access.unavailable === undefined,
  )

  const pageTitle = t('quiz.questionPreview.title')
  useEffect(() => {
    const previous = document.title
    document.title = `${pageTitle} · elgo-lms`
    return () => {
      document.title = previous
    }
  }, [pageTitle])

  const closeWindow = () => {
    window.close()
    // Fallback if browser blocks window.close() on a tab not opened by script.
    if (!window.closed) {
      void navigate(courseRoute(courseId, QUESTIONS_TAB))
    }
  }

  if (access.unavailable !== undefined) {
    return (
      <div className="min-h-svh bg-bg px-5 py-10 text-foreground sm:px-8">
        <div className="mx-auto max-w-2xl space-y-5 rounded-md border border-border bg-surface p-8 shadow-card">
          <div className="flex items-start justify-between gap-4">
            <div className="space-y-1.5">
              <h1 className="font-display text-2xl font-medium text-foreground">
                {access.unavailable.forbidden?.title ?? t('formPage.forbiddenTitle')}
              </h1>
              <p className="text-sm text-text-muted">
                {access.unavailable.forbidden?.body ?? t('quiz.bank.forbidden')}
              </p>
            </div>
            <Button variant="secondary" size="sm" onClick={closeWindow}>
              <X className="h-4 w-4" aria-hidden="true" />
              <span>{t('quiz.questionPreview.closeWindow')}</span>
            </Button>
          </div>
          {access.unavailable.error !== undefined && (
            <ErrorNotice
              message={toFormError(access.unavailable.error, undefined, undefined, locale).message}
              onRetry={access.unavailable.onRetry}
            />
          )}
        </div>
      </div>
    )
  }

  if (query.isPending) {
    return (
      <div className="flex min-h-svh items-center justify-center bg-bg px-6 text-foreground">
        <p role="status" aria-live="polite" className="text-sm text-text-muted">
          {t('quiz.questionPreview.loading')}
        </p>
      </div>
    )
  }

  if (query.isError || query.data === undefined) {
    const status = query.error instanceof ApiError ? query.error.status : 0
    return (
      <div className="min-h-svh bg-bg px-5 py-10 text-foreground sm:px-8">
        <div className="mx-auto max-w-2xl space-y-5 rounded-md border border-border bg-surface p-8 shadow-card">
          <div className="flex items-start justify-between gap-4">
            <div className="space-y-1.5">
              <h1 className="font-display text-2xl font-medium text-foreground">
                {status === 404
                  ? t('quiz.questionPreview.notFoundTitle')
                  : t('quiz.questionPreview.title')}
              </h1>
              <p className="text-sm text-text-muted">
                {status === 404
                  ? t('quiz.questionPreview.notFoundBody')
                  : toFormError(query.error, undefined, undefined, locale).message}
              </p>
            </div>
            <Button variant="secondary" size="sm" onClick={closeWindow}>
              <X className="h-4 w-4" aria-hidden="true" />
              <span>{t('quiz.questionPreview.closeWindow')}</span>
            </Button>
          </div>
          {status !== 404 && (
            <Button variant="secondary" size="sm" onClick={() => void query.refetch()}>
              {t('common.retry')}
            </Button>
          )}
        </div>
      </div>
    )
  }

  if (query.data.course_id !== courseId) {
    return <Navigate to={previewQuestionRoute(query.data.course_id, questionId)} replace />
  }

  return (
    <QuestionPreviewBody
      key={query.data.id}
      question={query.data}
      courseTitle={access.course.title}
      onCloseWindow={closeWindow}
    />
  )
}
