import { ArrowLeft } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { Link, Navigate, useParams, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { Button, buttonClassName, Input, RadioGroup } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useCourseIndexSidebar } from '../../courses/hooks/useCourseIndexSidebar.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { LessonNotice } from '../components/LessonNotice.tsx'
import { LessonStartButton } from '../components/LessonOverview.tsx'
import { LessonSteps } from '../components/LessonSteps.tsx'
import {
  afterStep,
  hasStepFeedback,
  MAX_ANSWER_LENGTH,
  playProgress,
  toStepInput,
} from '../lesson/guards.ts'
import type { LessonAnswerDraft } from '../lesson/guards.ts'
import type {
  Lesson,
  LessonPlayPage,
  LessonPlayState,
  LessonStepResult,
} from '../lesson/types.ts'
import {
  useLessonPlayMutations,
  useLessonPlayQuery,
  useLessonQuery,
} from '../lesson/useLessonQueries.ts'
import { activityRoute, formatScore, lessonAttemptRoute } from '../utils/format.ts'

/** Puts keyboard and screen reader users at the top of each new screen. */
function ScreenHeading({ children }: { readonly children: ReactNode }) {
  const ref = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    ref.current?.focus()
  }, [])
  return (
    <h1
      ref={ref}
      tabIndex={-1}
      className="font-display text-2xl leading-tight font-medium tracking-tight wrap-anywhere text-foreground outline-none sm:text-3xl"
    >
      {children}
    </h1>
  )
}

function Progress({ state }: { readonly state: LessonPlayState }) {
  const { t } = useI18n()
  const percent = playProgress(state)
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 text-xs text-text-muted tabular-nums">
        <span>{t('activity.lesson.attemptNumber', { number: state.attempt.attempt_number })}</span>
        <span>
          {state.attempt.status === 'completed'
            ? t('activity.lesson.status_completed')
            : t('activity.lesson.progressText', {
                step: state.attempt.step_count + 1,
                done: state.pages_done,
                total: state.page_count,
              })}
        </span>
      </div>
      <div
        role="progressbar"
        aria-label={t('activity.lesson.progressAria')}
        aria-valuenow={percent}
        aria-valuemin={0}
        aria-valuemax={100}
        className="h-2 w-full overflow-hidden rounded-full bg-surface-muted"
      >
        <div
          className="h-full rounded-full bg-primary transition-[width] duration-300 motion-reduce:transition-none"
          style={{ width: `${percent}%` }}
        />
      </div>
    </div>
  )
}

/** One page of the lesson: its content, and the ways on. */
function PageScreen({
  page,
  pending,
  onAnswer,
}: {
  readonly page: LessonPlayPage
  readonly pending: boolean
  readonly onAnswer: (answer: LessonAnswerDraft) => void
}) {
  const { t } = useI18n()
  const [branchId, setBranchId] = useState('')
  const [text, setText] = useState('')
  const [missing, setMissing] = useState(false)

  const submitQuestion = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const typed = page.question_type === 'short_text'
    if (typed ? text.trim() === '' : branchId === '') {
      setMissing(true)
      return
    }
    setMissing(false)
    onAnswer(typed ? { kind: 'text', text } : { kind: 'choice', branchId })
  }

  return (
    <article className="space-y-6 rounded-md border border-border bg-surface p-5 shadow-card sm:p-7">
      <ScreenHeading>{page.title}</ScreenHeading>
      {page.body_html !== '' && <SafeContent content={page.body_html} format="html" />}

      {page.kind === 'question' ? (
        <form noValidate onSubmit={submitQuestion} className="space-y-5 border-t border-border pt-5">
          {page.question_type === 'short_text' ? (
            <Input
              label={t('activity.lesson.yourAnswer')}
              name="answer_text"
              value={text}
              onChange={(event) => setText(event.target.value)}
              error={missing ? t('activity.lesson.typeAnswerFirst') : undefined}
              maxLength={MAX_ANSWER_LENGTH}
              autoComplete="off"
              required
            />
          ) : (
            <div className="space-y-2">
              <RadioGroup<string>
                legend={t('activity.lesson.chooseAnswer')}
                name="branch_id"
                value={branchId}
                columns={1}
                options={page.choices.map((choice) => ({ value: choice.id, label: choice.label }))}
                onChange={(value) => {
                  setBranchId(value)
                  setMissing(false)
                }}
              />
              {missing && (
                <p role="alert" className="text-xs font-medium text-danger">
                  {t('activity.lesson.chooseAnswerFirst')}
                </p>
              )}
            </div>
          )}
          <Button type="submit" variant="primary" loading={pending}>
            {pending ? t('activity.lesson.sendingAnswer') : t('activity.lesson.sendAnswer')}
          </Button>
        </form>
      ) : (
        <div className="flex flex-col items-stretch gap-2 border-t border-border pt-5 sm:flex-row sm:flex-wrap sm:items-start">
          {page.choices.length === 0 ? (
            <Button
              variant="primary"
              loading={pending}
              onClick={() => onAnswer({ kind: 'continue' })}
            >
              {t('activity.lesson.continue')}
            </Button>
          ) : (
            page.choices.map((choice) => (
              <Button
                key={choice.id}
                variant={page.choices.length === 1 ? 'primary' : 'secondary'}
                disabled={pending}
                className="h-auto! min-h-9 max-w-full py-1.5 text-start wrap-anywhere"
                onClick={() => onAnswer({ kind: 'choice', branchId: choice.id })}
              >
                {choice.label}
              </Button>
            ))
          )}
        </div>
      )}
    </article>
  )
}

interface StepFeedback {
  readonly page: LessonPlayPage
  readonly answer: LessonAnswerDraft
  readonly result: LessonStepResult
}

/** What an answer led to, before the next page is shown. */
function FeedbackScreen({
  feedback,
  onContinue,
}: {
  readonly feedback: StepFeedback
  readonly onContinue: () => void
}) {
  const { t, locale } = useI18n()
  const { page, answer, result } = feedback
  const given =
    answer.kind === 'text'
      ? answer.text.trim()
      : answer.kind === 'choice'
        ? page.choices.find((choice) => choice.id === answer.branchId)?.label
        : undefined
  const continueLabels = {
    next: t('activity.lesson.continue'),
    again: t('activity.lesson.tryAgain'),
    result: t('activity.lesson.showResult'),
  } as const

  return (
    <article className="space-y-5 rounded-md border border-border bg-surface p-5 shadow-card sm:p-7">
      <ScreenHeading>{page.title}</ScreenHeading>

      {given !== undefined && (
        <p className="text-sm wrap-anywhere text-foreground">
          <span className="text-text-muted">
            {page.kind === 'question'
              ? t('activity.lesson.answerLabel')
              : t('activity.lesson.choiceLabel')}
            :{' '}
          </span>
          {given}
        </p>
      )}

      {result.is_correct !== null && (
        <LessonNotice
          tone={result.is_correct ? 'success' : 'warning'}
          title={result.is_correct ? t('activity.lesson.correct') : t('activity.lesson.incorrect')}
        >
          {result.points_possible > 0 && (
            <p className="tabular-nums">
              {t('activity.lesson.pointsOf', {
                earned: formatScore(result.points_awarded, locale),
                possible: formatScore(result.points_possible, locale),
              })}
            </p>
          )}
        </LessonNotice>
      )}

      {result.response_html !== '' && <SafeContent content={result.response_html} format="html" />}

      {result.step_limit_reached && (
        <LessonNotice tone="warning" title={t('activity.lesson.stepLimitTitle')}>
          <p>{t('activity.lesson.stepLimitBody')}</p>
        </LessonNotice>
      )}

      <Button variant="primary" onClick={onContinue}>
        {continueLabels[afterStep(result, page.id)]}
      </Button>
    </article>
  )
}

/** The score of a completed attempt, and what can be done next. */
function ResultScreen({
  lesson,
  state,
  reviewOpen,
}: {
  readonly lesson: Lesson
  readonly state: LessonPlayState
  readonly reviewOpen: boolean
}) {
  const { t, locale } = useI18n()
  const [reviewing, setReviewing] = useState(reviewOpen)
  const { attempt } = state
  const outOf = (score: number) =>
    `${formatScore(score, locale)} / ${formatScore(lesson.max_score, locale)}`
  const facts = [
    ...(attempt.max_points > 0
      ? [
          {
            label: t('activity.lesson.colPoints'),
            value: `${formatScore(attempt.earned_points, locale)} / ${formatScore(attempt.max_points, locale)}`,
          },
        ]
      : []),
    ...(lesson.final_score !== null
      ? [
          {
            label: `${t('activity.lesson.finalScore')} (${t(`activity.lesson.grading_${lesson.grading_method}`).toLowerCase()})`,
            value: outOf(lesson.final_score),
          },
        ]
      : []),
    {
      label: t('activity.lesson.attemptsLeft'),
      value:
        lesson.attempts_left === null
          ? t('activity.lesson.unlimited')
          : String(lesson.attempts_left),
    },
  ]

  return (
    <article className="space-y-6 rounded-md border border-border bg-surface p-5 shadow-card sm:p-7">
      <div className="space-y-1">
        <ScreenHeading>{t('activity.lesson.resultHeading')}</ScreenHeading>
        <p className="text-sm wrap-anywhere text-text-muted">{lesson.activity.title}</p>
      </div>

      <div>
        <p className="text-xs text-text-muted">{t('activity.lesson.scoreOfAttempt')}</p>
        <p className="font-display text-4xl font-medium text-foreground tabular-nums">
          {attempt.score !== null ? outOf(attempt.score) : '–'}
        </p>
      </div>

      <dl className="grid gap-x-6 gap-y-3 sm:grid-cols-3">
        {facts.map((fact) => (
          <div key={fact.label}>
            <dt className="text-xs text-text-muted">{fact.label}</dt>
            <dd className="text-sm font-medium text-foreground tabular-nums">{fact.value}</dd>
          </div>
        ))}
      </dl>

      <div className="flex flex-wrap items-start gap-3">
        {lesson.can_start && <LessonStartButton lesson={lesson} />}
        <Link to={activityRoute(lesson.activity)} className={buttonClassName('secondary')}>
          {t('activity.lesson.backToLesson')}
        </Link>
      </div>

      {lesson.allow_review && (
        <section className="space-y-3 border-t border-border pt-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h2 className="font-display text-lg font-semibold text-foreground">
              {t('activity.lesson.reviewHeading')}
            </h2>
            <Button
              size="sm"
              aria-expanded={reviewing}
              onClick={() => setReviewing((open) => !open)}
            >
              {reviewing ? t('activity.lesson.hideSteps') : t('activity.lesson.showSteps')}
            </Button>
          </div>
          {reviewing && <LessonSteps activityId={lesson.activity.id} attemptId={attempt.id} />}
        </section>
      )}
    </article>
  )
}

function Player({
  lesson,
  attemptId,
  reviewOpen,
}: {
  readonly lesson: Lesson
  readonly attemptId: string
  readonly reviewOpen: boolean
}) {
  const { t, locale } = useI18n()
  const activityId = lesson.activity.id
  const query = useLessonPlayQuery(activityId, attemptId)
  const { submit } = useLessonPlayMutations(activityId)
  const [feedback, setFeedback] = useState<StepFeedback | null>(null)
  const [error, setError] = useState<string | null>(null)

  const state = query.data
  if (state === undefined) {
    if (!query.isError) {
      return (
        <p role="status" aria-live="polite" className="text-sm text-text-muted">
          {t('activity.lesson.attemptLoading')}
        </p>
      )
    }
    return (
      <ErrorNotice
        message={
          toFormError(
            query.error,
            {
              403: t('activity.lesson.blocked_participants_only'),
              404: t('activity.lesson.attemptNotFound'),
            },
            {
              lesson_not_open: t('activity.lesson.blocked_not_open'),
              lesson_closed: t('activity.lesson.errClosedMidway'),
            },
            locale,
          ).message
        }
        onRetry={() => void query.refetch()}
      />
    )
  }

  const answerPage = async (page: LessonPlayPage, answer: LessonAnswerDraft) => {
    const body = toStepInput(state, answer)
    if (body === null) {
      return
    }
    setError(null)
    try {
      const result = await submit.mutateAsync({ attemptId, body })
      setFeedback(hasStepFeedback(result) ? { page, answer, result } : null)
    } catch (cause: unknown) {
      setError(
        toFormError(
          cause,
          { 400: t('activity.lesson.errPageChanged'), 403: t('activity.lesson.blocked_participants_only') },
          {
            lesson_page_changed: t('activity.lesson.errPageChanged'),
            lesson_attempt_completed: t('activity.lesson.errAttemptCompleted'),
            lesson_not_open: t('activity.lesson.blocked_not_open'),
            lesson_closed: t('activity.lesson.errClosedMidway'),
            rate_limited: t('activity.lesson.errRateLimited'),
          },
          locale,
        ).message,
      )
      // The page moved on in another tab, or was changed by the teacher.
      if (cause instanceof ApiError && (cause.status === 409 || cause.status === 400)) {
        void query.refetch()
      }
    }
  }

  return (
    <div className="space-y-5">
      <Progress state={state} />
      {error !== null && <ErrorNotice message={error} />}
      {feedback !== null ? (
        <FeedbackScreen
          key={`feedback-${feedback.result.state.attempt.step_count}`}
          feedback={feedback}
          onContinue={() => setFeedback(null)}
        />
      ) : state.page !== undefined ? (
        <PageScreen
          key={`${state.page.id}:${state.attempt.step_count}`}
          page={state.page}
          pending={submit.isPending}
          onAnswer={(answer) => {
            if (state.page !== undefined) {
              void answerPage(state.page, answer)
            }
          }}
        />
      ) : (
        <ResultScreen lesson={lesson} state={state} reviewOpen={reviewOpen} />
      )}
    </div>
  )
}

/** Takes a participant through one attempt of a lesson, page by page. */
export function LessonPlayerPage() {
  const { t, locale } = useI18n()
  const { courseId = '', activityId = '', attemptId = '' } = useParams()
  const [search] = useSearchParams()
  const reviewOpen = search.get('review') === '1'

  const lessonQuery = useLessonQuery(activityId)
  const lesson = lessonQuery.data
  const resolvedCourseId = lesson?.activity.course_id ?? courseId
  const course = useCourseQuery(resolvedCourseId).data
  useCourseIndexSidebar({ course, activeActivityId: activityId })

  if (lesson !== undefined && lesson.activity.course_id !== courseId) {
    return <Navigate to={lessonAttemptRoute(lesson.activity, attemptId, reviewOpen)} replace />
  }

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <Link
        to={activityRoute({ course_id: resolvedCourseId, id: activityId })}
        className={buttonClassName('ghost', 'sm', '-ms-2.5 max-w-full')}
      >
        <ArrowLeft className="h-3.5 w-3.5 shrink-0 rtl:rotate-180" aria-hidden="true" />
        <span className="truncate">
          {lesson?.activity.title ?? t('activity.lesson.backToLesson')}
        </span>
      </Link>

      {lesson === undefined ? (
        lessonQuery.isError ? (
          <ErrorNotice
            message={toFormError(lessonQuery.error, {}, {}, locale).message}
            onRetry={() => void lessonQuery.refetch()}
          />
        ) : (
          <p role="status" aria-live="polite" className="text-sm text-text-muted">
            {t('activity.lesson.loading')}
          </p>
        )
      ) : (
        // Keyed so that feedback never carries over into another attempt.
        <Player key={attemptId} lesson={lesson} attemptId={attemptId} reviewOpen={reviewOpen} />
      )}
    </div>
  )
}
