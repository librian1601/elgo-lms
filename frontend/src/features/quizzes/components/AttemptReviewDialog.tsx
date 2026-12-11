import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Button, Dialog, Input, StatusIndicator, Textarea } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatDateTime, formatScore, invalidField } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import { useAttemptQuery, useGradeResponseMutation } from '../hooks/useQuizQueries.ts'
import type { Attempt, AttemptQuestion, AttemptResponse, AttemptSummary } from '../types.ts'
import {
  getAttemptStatusMeta,
  getQuestionKindLabel,
  getSubmitReasonLabel,
  participantLabel,
} from '../utils/format.ts'
import { AnswerKeyText, AnswerText, ResponseOutcome } from './AnswerSummary.tsx'

const MAX_FEEDBACK = 20_000

/** Points a grader gives: from 0 to the question's points, two decimals. */
function parseAward(input: string, limit: number): number | null {
  const normalized = input.trim().replace(',', '.')
  if (!/^\d+(?:\.\d{1,2})?$/.test(normalized)) {
    return null
  }
  const value = Number(normalized)
  return value <= limit ? value : null
}

interface EssayGradeFormProps {
  readonly quizId: string
  readonly attemptId: string
  readonly question: AttemptQuestion
  readonly response: AttemptResponse | undefined
  readonly number: number
}

function EssayGradeForm({ quizId, attemptId, question, response, number }: EssayGradeFormProps) {
  const { t, locale } = useI18n()
  const formId = useId()
  const grade = useGradeResponseMutation(quizId, attemptId)
  const [points, setPoints] = useState(
    response?.points_awarded === undefined ? '' : String(response.points_awarded),
  )
  const [feedback, setFeedback] = useState(response?.feedback ?? '')
  const [error, setError] = useState<FormError | null>(null)
  const [saved, setSaved] = useState(false)
  const fields = error?.fields ?? NO_FIELD_ERRORS
  const maxPointsText = formatScore(question.points, locale)

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError(null)
    setSaved(false)
    try {
      const value = parseAward(points, question.points)
      if (value === null) {
        throw invalidField(
          'points_awarded',
          t('quiz.review.essayPointsRangeError', { max: maxPointsText }),
        )
      }
      await grade.mutateAsync({
        questionId: question.question_id,
        body: { points_awarded: value, feedback },
      })
      setSaved(true)
    } catch (cause: unknown) {
      setError(
        toFormError(
          cause,
          { 403: t('quiz.review.gradeForbidden') },
          { attempt_not_submitted: t('quiz.review.attemptNotSubmitted') },
          locale,
        ),
      )
      focusFirstInvalid(formId)
    }
  }

  return (
    <form
      id={formId}
      noValidate
      aria-label={t('quiz.review.essayFormAria', { number })}
      onSubmit={(event) => void save(event)}
      className="space-y-3 border-s-2 border-accent bg-surface-muted px-4 py-4"
    >
      {error !== null && <ErrorNotice message={error.message} />}
      <div className="sm:w-56">
        <Input
          label={t('quiz.review.essayPointsLabel', { max: maxPointsText })}
          name="points_awarded"
          inputMode="decimal"
          mono
          value={points}
          onChange={(event) => {
            setPoints(event.target.value)
            setSaved(false)
          }}
          error={fields['points_awarded']}
          autoComplete="off"
          required
        />
      </div>
      <Textarea
        label={t('grading.feedbackLabel')}
        name="feedback"
        rows={4}
        value={feedback}
        onChange={(event) => {
          setFeedback(event.target.value)
          setSaved(false)
        }}
        error={fields['feedback']}
        maxLength={MAX_FEEDBACK}
      />
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" variant="primary" size="sm" loading={grade.isPending}>
          {grade.isPending ? t('common.saving') : t('quiz.review.essaySave')}
        </Button>
        {saved && (
          <p role="status" className="text-sm font-medium text-success-foreground">
            {t('quiz.review.essaySaved')}
          </p>
        )}
      </div>
    </form>
  )
}

function ReviewBody({ attempt, quizId }: { readonly attempt: Attempt; readonly quizId: string }) {
  const { t, locale } = useI18n()
  const responses = new Map(attempt.responses.map((response) => [response.question_id, response]))
  const status = getAttemptStatusMeta(attempt.status, locale)
  const gradable = attempt.status === 'grading' || attempt.status === 'graded'

  return (
    <div className="space-y-6">
      <div className="space-y-2">
        <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-text-muted">
          <span>{t('quiz.attemptOrdinal', { number: attempt.attempt_number })}</span>
          <StatusIndicator label={status.label} tone={status.tone} />
          {attempt.submit_reason !== undefined && (
            <span>{getSubmitReasonLabel(attempt.submit_reason, locale)}</span>
          )}
          {attempt.submitted_at !== undefined && (
            <span className="tabular-nums">{formatDateTime(attempt.submitted_at, locale)}</span>
          )}
        </p>
        <p className="font-mono text-foreground tabular-nums" data-score={attempt.score}>
          {attempt.score !== undefined ? (
            <>
              <span className="text-2xl font-medium">{formatScore(attempt.score, locale)}</span>
              <span className="text-text-muted"> / {formatScore(attempt.max_score, locale)}</span>
            </>
          ) : (
            <span className="font-sans text-sm text-text-muted">
              {attempt.status === 'in_progress'
                ? t('quiz.review.inProgressNote')
                : t('quiz.review.awaitingEssaysNote')}
            </span>
          )}
        </p>
      </div>

      <ol className="divide-y divide-border border-y border-border">
        {attempt.questions.map((question, index) => {
          const response = responses.get(question.question_id)
          const number = index + 1
          const rubric = question.answer_key?.rubric
          return (
            <li key={question.question_id} className="space-y-4 py-5">
              <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                <h3 className="font-display text-lg font-medium text-foreground">
                  {t('quiz.questionNumber', { number })}
                  <span className="ms-3 font-sans text-xs font-normal text-text-muted">
                    {getQuestionKindLabel(question.kind, locale)}
                  </span>
                </h3>
                <p className="font-mono text-sm text-foreground tabular-nums">
                  {response?.points_awarded !== undefined
                    ? formatScore(response.points_awarded, locale)
                    : '–'}
                  <span className="text-text-muted">
                    {' '}
                    / {formatScore(question.points, locale)} {t('quiz.pointsUnit')}
                  </span>
                </p>
              </div>
              <SafeContent content={question.prompt} format="markdown" />
              <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-[9rem_minmax(0,1fr)]">
                <dt className="text-text-muted">{t('quiz.review.studentAnswer')}</dt>
                <dd className="min-w-0">
                  <AnswerText question={question} answer={response?.answer_payload} />
                </dd>
                {attempt.status !== 'in_progress' && (
                  <>
                    <dt className="text-text-muted">{t('quiz.review.outcome')}</dt>
                    <dd>
                      <ResponseOutcome question={question} response={response} />
                    </dd>
                  </>
                )}
                {question.answer_key !== undefined && question.kind !== 'essay' && (
                  <>
                    <dt className="text-text-muted">{t('quiz.review.answerKey')}</dt>
                    <dd className="min-w-0">
                      <AnswerKeyText question={question} answerKey={question.answer_key} />
                    </dd>
                  </>
                )}
                {question.kind === 'essay' && rubric !== undefined && rubric.trim() !== '' && (
                  <>
                    <dt className="text-text-muted">{t('quiz.review.rubric')}</dt>
                    <dd className="min-w-0">
                      <SafeContent content={rubric} format="markdown" className="text-sm" />
                    </dd>
                  </>
                )}
              </dl>
              {question.kind === 'essay' && gradable && (
                <EssayGradeForm
                  quizId={quizId}
                  attemptId={attempt.id}
                  question={question}
                  response={response}
                  number={number}
                />
              )}
            </li>
          )
        })}
      </ol>
    </div>
  )
}

export interface AttemptReviewDialogProps {
  readonly quizId: string
  readonly attempt: AttemptSummary
  readonly onClose: () => void
}

/** One student's attempt in full, with the essays to grade. */
export function AttemptReviewDialog({ quizId, attempt, onClose }: AttemptReviewDialogProps) {
  const { t, locale } = useI18n()
  const query = useAttemptQuery(attempt.id)

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('quiz.review.dialogTitle')}
      description={participantLabel(attempt, locale)}
      size="lg"
      closeOnBackdrop={false}
      footer={<Button onClick={onClose}>{t('common.close')}</Button>}
    >
      {query.data !== undefined ? (
        <ReviewBody attempt={query.data} quizId={quizId} />
      ) : query.isError ? (
        <ErrorNotice
          message={toFormError(query.error, undefined, undefined, locale).message}
          onRetry={() => void query.refetch()}
        />
      ) : (
        <p aria-live="polite" className="text-sm text-text-muted">
          {t('quiz.review.loading')}
        </p>
      )}
    </Dialog>
  )
}
