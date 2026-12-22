import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Navigate, useParams } from 'react-router'
import { FormPageLayout } from '../../../components/layout/FormPageLayout.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { useFormPageNavigation } from '../../../components/layout/formPageNavigation.ts'
import { Input, StatusIndicator, Textarea } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { activityRoute, formatDateTime, formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import {
  focusFirstInvalid,
  NO_FIELD_ERRORS,
  revealFormError,
  toFormError,
} from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { AnswerKeyText, AnswerText, ResponseOutcome } from '../components/AnswerSummary.tsx'
import { PassStatus, SectionScoresTable } from '../components/SectionScores.tsx'
import {
  useAttemptQuery,
  useGradeResponseMutation,
  useQuizQuery,
} from '../hooks/useQuizQueries.ts'
import type { Attempt, AttemptQuestion, AttemptResponse } from '../types.ts'
import {
  getAttemptStatusMeta,
  getQuestionKindLabel,
  getSubmitReasonLabel,
  participantLabel,
} from '../utils/format.ts'
import { sectionTitleOf, shortSectionTitle } from '../utils/quizSections.ts'
import { attemptReviewRoute } from '../utils/routes.ts'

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

/** An essay's grade as its inputs hold it. */
interface EssayDraft {
  readonly points: string
  readonly feedback: string
}

function savedDraft(response: AttemptResponse | undefined): EssayDraft {
  return {
    points: response?.points_awarded === undefined ? '' : String(response.points_awarded),
    feedback: response?.feedback ?? '',
  }
}

function isSame(a: EssayDraft, b: EssayDraft): boolean {
  return a.points === b.points && a.feedback === b.feedback
}

function isGradable(attempt: Attempt): boolean {
  return attempt.status === 'grading' || attempt.status === 'graded'
}

interface EssayGradeFieldsProps {
  readonly question: AttemptQuestion
  readonly number: number
  readonly value: EssayDraft
  readonly onChange: (value: EssayDraft) => void
  readonly error: FormError | undefined
  readonly saved: boolean
}

function EssayGradeFields({
  question,
  number,
  value,
  onChange,
  error,
  saved,
}: EssayGradeFieldsProps) {
  const { t, locale } = useI18n()
  const fields = error?.fields ?? NO_FIELD_ERRORS
  const maxPointsText = formatScore(question.points, locale)

  return (
    <fieldset className="space-y-3 border-s-2 border-accent bg-surface-muted px-4 py-4">
      <legend className="sr-only">{t('quiz.review.essayFormAria', { number })}</legend>
      {error !== undefined && Object.keys(error.fields).length === 0 && (
        <div data-form-error="">
          <ErrorNotice message={error.message} />
        </div>
      )}
      <div className="sm:w-56">
        <Input
          label={t('quiz.review.essayPointsLabel', { max: maxPointsText })}
          name="points_awarded"
          inputMode="decimal"
          mono
          value={value.points}
          onChange={(event) => onChange({ ...value, points: event.target.value })}
          error={fields['points_awarded']}
          autoComplete="off"
          required
        />
      </div>
      <Textarea
        label={t('grading.feedbackLabel')}
        name="feedback"
        rows={4}
        value={value.feedback}
        onChange={(event) => onChange({ ...value, feedback: event.target.value })}
        error={fields['feedback']}
        maxLength={MAX_FEEDBACK}
      />
      {saved && (
        <p role="status" className="text-sm font-medium text-success-foreground">
          {t('quiz.review.essaySaved')}
        </p>
      )}
    </fieldset>
  )
}

function AttemptSummaryHeader({ attempt }: { readonly attempt: Attempt }) {
  const { t, locale } = useI18n()
  const status = getAttemptStatusMeta(attempt.status, locale)

  return (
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
      <PassStatus passed={attempt.passed} variant="badge" />
      {attempt.section_scores.length > 0 && (
        <section aria-label={t('quiz.sections.scoresTitle')} className="pt-2">
          <SectionScoresTable scores={attempt.section_scores} />
        </section>
      )}
    </div>
  )
}

interface ReviewFormProps {
  readonly quizId: string
  /** The attempt as last read; a save or a refetch replaces it. */
  readonly attempt: Attempt
  readonly title: string
  readonly description: string
  readonly breadcrumbs: readonly FormPageCrumb[]
  readonly fallbackPath: string
}

/**
 * One student's attempt in full. Essays are graded in place, and the page's
 * Save stores every essay grade that changed.
 */
function ReviewForm({
  quizId,
  attempt,
  title,
  description,
  breadcrumbs,
  fallbackPath,
}: ReviewFormProps) {
  const { t, locale } = useI18n()
  const formId = useId()
  const navigation = useFormPageNavigation(fallbackPath)
  const grade = useGradeResponseMutation(quizId, attempt.id)
  // Only the essays the grader touched: the rest follow what the server holds.
  const [edits, setEdits] = useState<ReadonlyMap<string, EssayDraft>>(() => new Map())
  const [errors, setErrors] = useState<ReadonlyMap<string, FormError>>(() => new Map())
  const [savedIds, setSavedIds] = useState<ReadonlySet<string>>(() => new Set())
  const [pending, setPending] = useState(false)
  const responses = new Map(attempt.responses.map((response) => [response.question_id, response]))
  const gradable = isGradable(attempt)
  const essays = gradable ? attempt.questions.filter((question) => question.kind === 'essay') : []

  const savedOf = (questionId: string) => savedDraft(responses.get(questionId))
  const valueOf = (questionId: string) => edits.get(questionId) ?? savedOf(questionId)
  const changed = essays.filter((question) => {
    const edit = edits.get(question.question_id)
    return edit !== undefined && !isSame(edit, savedOf(question.question_id))
  })

  const edit = (questionId: string, value: EssayDraft) => {
    setEdits((current) => new Map(current).set(questionId, value))
    setSavedIds((current) => {
      const next = new Set(current)
      next.delete(questionId)
      return next
    })
  }

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (pending) {
      return
    }
    // Every changed grade is checked before any is sent.
    const invalid = new Map<string, FormError>()
    const awards = new Map<string, number>()
    for (const question of changed) {
      const value = parseAward(valueOf(question.question_id).points, question.points)
      if (value === null) {
        invalid.set(question.question_id, {
          message: '',
          fields: {
            points_awarded: t('quiz.review.essayPointsRangeError', {
              max: formatScore(question.points, locale),
            }),
          },
        })
      } else {
        awards.set(question.question_id, value)
      }
    }
    setErrors(invalid)
    if (invalid.size > 0) {
      focusFirstInvalid(formId)
      return
    }

    setPending(true)
    for (const question of changed) {
      const questionId = question.question_id
      try {
        await grade.mutateAsync({
          questionId,
          body: {
            points_awarded: awards.get(questionId) ?? 0,
            feedback: valueOf(questionId).feedback,
          },
        })
        setEdits((current) => {
          const next = new Map(current)
          next.delete(questionId)
          return next
        })
        setSavedIds((current) => new Set(current).add(questionId))
      } catch (cause: unknown) {
        // The rest wait: a refusal here would most likely refuse them too.
        setErrors(
          new Map([
            [
              questionId,
              toFormError(
                cause,
                { 403: t('quiz.review.gradeForbidden') },
                { attempt_not_submitted: t('quiz.review.attemptNotSubmitted') },
                locale,
              ),
            ],
          ]),
        )
        setPending(false)
        revealFormError(formId)
        return
      }
    }
    navigation.finish(fallbackPath)
  }

  return (
    <FormPageLayout
      title={title}
      description={description}
      breadcrumbs={breadcrumbs}
      backTo={navigation.backTo}
      backLabel={t('formPage.back')}
      onLeave={navigation.leave}
      isDirty={changed.length > 0}
      width="wide"
      actions={
        essays.length > 0
          ? {
              formId,
              submitLabel: t('quiz.review.saveGrades'),
              pendingLabel: t('common.saving'),
              pending,
              submitDisabled: changed.length === 0,
            }
          : undefined
      }
    >
      <form
        id={formId}
        noValidate
        onSubmit={(event) => void save(event)}
        className="space-y-6"
      >
        <AttemptSummaryHeader attempt={attempt} />

        <ol className="divide-y divide-border border-y border-border">
          {attempt.questions.map((question, index) => {
            const response = responses.get(question.question_id)
            const sectionTitle = sectionTitleOf(question)
            const number = index + 1
            const rubric = question.answer_key?.rubric
            return (
              <li key={question.question_id} className="space-y-4 py-5">
                <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                  <h2 className="font-display text-lg font-medium text-foreground">
                    {t('quiz.questionNumber', { number })}
                    <span className="ms-3 font-sans text-xs font-normal text-text-muted">
                      {sectionTitle !== null && `${shortSectionTitle(sectionTitle)} · `}
                      {getQuestionKindLabel(question.kind, locale)}
                    </span>
                  </h2>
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
                        <AnswerKeyText
                          question={question}
                          answerKey={question.answer_key}
                          answer={response?.answer_payload}
                        />
                      </dd>
                    </>
                  )}
                  {question.answer_key?.explanation !== undefined &&
                    question.answer_key.explanation.trim() !== '' && (
                      <>
                        <dt className="text-text-muted">{t('quiz.review.explanation')}</dt>
                        <dd className="min-w-0">
                          <SafeContent
                            content={question.answer_key.explanation}
                            format="markdown"
                            className="text-sm"
                          />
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
                  <EssayGradeFields
                    question={question}
                    number={number}
                    value={valueOf(question.question_id)}
                    onChange={(value) => edit(question.question_id, value)}
                    error={errors.get(question.question_id)}
                    saved={savedIds.has(question.question_id)}
                  />
                )}
              </li>
            )
          })}
        </ol>
      </form>
    </FormPageLayout>
  )
}

export function AttemptReviewPage() {
  const { t } = useI18n()
  const { courseId = '', quizId = '', attemptId = '' } = useParams()
  const access = useTeachingCourse(courseId, 'quiz:grade', t('quiz.review.gradeForbidden'))
  const attemptQuery = useAttemptQuery(attemptId)
  // Only for the breadcrumb and description: the review does not wait for it.
  const quiz = useQuizQuery(quizId).data
  // Shown once read now, so that grading never starts from an old cached copy.
  const [ready, setReady] = useState(false)
  const title = t('quiz.review.dialogTitle')
  const fallbackPath = activityRoute({ course_id: courseId, id: quizId })
  const attempt = attemptQuery.data

  if (!ready && attemptQuery.isFetchedAfterMount && !attemptQuery.isError && attempt !== undefined) {
    setReady(true)
  }

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        {...access.unavailable}
      />
    )
  }

  const crumbs: FormPageCrumb[] = [courseCrumb(access.course)]
  if (quiz !== undefined) {
    crumbs.push({ label: quiz.title, to: activityRoute(quiz) })
  }

  if (!ready || attempt === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[...crumbs, { label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={attemptQuery.isError ? attemptQuery.error : undefined}
        onRetry={() => void attemptQuery.refetch()}
        loadingLabel={t('quiz.review.loading')}
        forbidden={{ title: t('formPage.forbiddenTitle'), body: t('quiz.review.gradeForbidden') }}
        notFound={{
          title: t('quiz.review.notFoundTitle'),
          body: t('quiz.review.notFoundBody'),
        }}
      />
    )
  }
  // An attempt opened under another quiz's address moves to its own.
  if (attempt.quiz_id !== quizId) {
    return <Navigate to={attemptReviewRoute(courseId, attempt.quiz_id, attempt.id)} replace />
  }

  const name = participantLabel(attempt, t)

  // Keyed so that grades never carry over between attempts.
  return (
    <ReviewForm
      key={attempt.id}
      quizId={quizId}
      attempt={attempt}
      title={title}
      description={
        quiz !== undefined ? t('quiz.review.pageDesc', { name, quiz: quiz.title }) : name
      }
      breadcrumbs={[...crumbs, { label: name }]}
      fallbackPath={fallbackPath}
    />
  )
}
