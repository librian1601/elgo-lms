import { Disclosure, StatusIndicator } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { stepsWithPages } from '../lesson/guards.ts'
import type { LessonAttemptStep, LessonReviewPage } from '../lesson/types.ts'
import { useLessonAttemptQuery } from '../lesson/useLessonQueries.ts'
import { formatScore } from '../utils/format.ts'

function StepItem({
  step,
  page,
  showBody,
}: {
  readonly step: LessonAttemptStep
  readonly page: LessonReviewPage | undefined
  readonly showBody: boolean
}) {
  const { t, locale } = useI18n()
  return (
    <li className="space-y-2 py-4 first:pt-1 last:pb-1">
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-1.5">
        <h4 className="min-w-0 text-sm font-semibold wrap-anywhere text-foreground">
          {step.step_order}. {page?.title ?? t('activity.lesson.pageGone')}
        </h4>
        {step.is_correct !== null && (
          <div className="flex shrink-0 items-center gap-3 text-xs text-text-muted">
            <StatusIndicator
              label={step.is_correct ? t('activity.lesson.correct') : t('activity.lesson.incorrect')}
              tone={step.is_correct ? 'success' : 'danger'}
            />
            {step.points_possible > 0 && (
              <span className="tabular-nums">
                {t('activity.lesson.pointsOf', {
                  earned: formatScore(step.points_awarded, locale),
                  possible: formatScore(step.points_possible, locale),
                })}
              </span>
            )}
          </div>
        )}
      </div>

      {showBody && page !== undefined && page.body_html !== '' && (
        <Disclosure title={t('activity.lesson.showPageBody')} compact>
          <SafeContent content={page.body_html} format="html" className="text-sm" />
        </Disclosure>
      )}

      {step.answer_text !== null && (
        <p className="text-sm wrap-anywhere text-foreground">
          <span className="text-text-muted">
            {page?.kind === 'question'
              ? t('activity.lesson.answerLabel')
              : t('activity.lesson.choiceLabel')}
            :{' '}
          </span>
          {step.answer_text}
        </p>
      )}
      {step.response_html !== '' && (
        <div className="border-s-2 border-border ps-3.5">
          <SafeContent content={step.response_html} format="html" className="text-sm" />
        </div>
      )}
    </li>
  )
}

export interface LessonStepsProps {
  readonly activityId: string
  readonly attemptId: string
}

/** Everything done in one attempt, step by step. Shows no answer not given. */
export function LessonSteps({ activityId, attemptId }: LessonStepsProps) {
  const { t, locale } = useI18n()
  const query = useLessonAttemptQuery(activityId, attemptId)

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={
          toFormError(
            query.error,
            {},
            {
              lesson_review_disabled: t('activity.lesson.errReviewDisabled'),
              lesson_attempt_in_progress: t('activity.lesson.errAttemptInProgress'),
            },
            locale,
          ).message
        }
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.lesson.stepsLoading')}
      </p>
    )
  }

  const rows = stepsWithPages(query.data)
  return rows.length === 0 ? (
    <p className="text-sm text-text-muted">{t('activity.lesson.stepsEmpty')}</p>
  ) : (
    <ol className="divide-y divide-border">
      {rows.map(({ step, page, first }) => (
        <StepItem key={step.id} step={step} page={page} showBody={first} />
      ))}
    </ol>
  )
}
