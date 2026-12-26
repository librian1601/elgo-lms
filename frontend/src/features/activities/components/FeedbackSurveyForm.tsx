import { useEffect, useId, useRef, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { ApiError } from '../../../api/types.ts'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import { useUnsavedChangesGuard } from '../../../components/layout/useUnsavedChangesGuard.ts'
import { Button, cn, Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { revealFormError, toFormError } from '../../courses/utils/format.ts'
import {
  DEFAULT_RATING_MAX,
  feedbackWindowState,
  hasAnswers,
  MAX_LONG_TEXT_LENGTH,
  MAX_SHORT_TEXT_LENGTH,
  parseAnswers,
  questionNumbers,
} from '../feedback/guards.ts'
import type {
  Feedback,
  FeedbackAnswerDraft,
  FeedbackAnswersDraft,
  FeedbackQuestion,
} from '../feedback/types.ts'
import { useFeedbackQuery, useSubmitFeedbackMutation } from '../feedback/useFeedbackQueries.ts'
import { useNow } from '../hooks/useNow.ts'

const ANSWER_FIELD = /^answers\.(.+)$/

interface QuestionFieldProps {
  readonly question: FeedbackQuestion
  readonly title: string
  readonly answer: FeedbackAnswerDraft | undefined
  readonly error: string | undefined
  readonly onChange: (answer: FeedbackAnswerDraft) => void
}

/** The frame of a question answered with radio buttons or checkboxes. */
function OptionGroup({
  title,
  hint,
  error,
  errorId,
  onClear,
  children,
}: {
  readonly title: string
  readonly hint?: string
  readonly error: string | undefined
  readonly errorId: string
  /** Radio buttons cannot be unticked, so an optional answer needs a way out. */
  readonly onClear?: () => void
  readonly children: ReactNode
}) {
  const { t } = useI18n()
  return (
    <fieldset aria-describedby={error !== undefined ? errorId : undefined}>
      <legend className="mb-1.5 text-sm font-medium wrap-anywhere whitespace-pre-line text-foreground">
        {title}
      </legend>
      {hint !== undefined && <p className="mb-1.5 text-xs text-text-muted">{hint}</p>}
      {children}
      {onClear !== undefined && (
        <Button variant="ghost" size="sm" className="mt-1.5 -ms-2.5" onClick={onClear}>
          {t('activity.feedback.clearAnswer')}
        </Button>
      )}
      {error !== undefined && (
        <p id={errorId} role="alert" className="mt-1.5 text-xs text-danger">
          {error}
        </p>
      )}
    </fieldset>
  )
}

function ChoiceQuestionField({ question, title, answer, error, onChange }: QuestionFieldProps) {
  const { t } = useI18n()
  const id = useId()
  const multiple = question.kind === 'multi_choice'
  const picked = answer?.optionIds ?? []

  const toggle = (optionId: string) => {
    if (!multiple) {
      onChange({ optionIds: [optionId] })
      return
    }
    onChange({
      optionIds: picked.includes(optionId)
        ? picked.filter((item) => item !== optionId)
        : [...picked, optionId],
    })
  }

  return (
    <OptionGroup
      title={title}
      hint={multiple ? t('activity.feedback.multiHint') : undefined}
      error={error}
      errorId={`${id}-error`}
      onClear={
        !multiple && !question.required && picked.length > 0
          ? () => onChange({ optionIds: [] })
          : undefined
      }
    >
      <div>
        {question.options.map((option) => (
          <label
            key={option.id}
            className="flex cursor-pointer items-start gap-2.5 border-t border-border py-2.5 text-sm text-foreground"
          >
            <input
              type={multiple ? 'checkbox' : 'radio'}
              name={`${id}-options`}
              checked={picked.includes(option.id)}
              aria-invalid={error !== undefined ? true : undefined}
              onChange={() => toggle(option.id)}
              className="mt-0.5 h-4 w-4 shrink-0 cursor-pointer accent-primary"
            />
            <span className="min-w-0 wrap-anywhere">{option.label}</span>
          </label>
        ))}
      </div>
    </OptionGroup>
  )
}

function RatingQuestionField({ question, title, answer, error, onChange }: QuestionFieldProps) {
  const { t } = useI18n()
  const id = useId()
  const max = question.rating_max ?? DEFAULT_RATING_MAX

  return (
    <OptionGroup
      title={title}
      hint={t('activity.feedback.ratingScale', { max })}
      error={error}
      errorId={`${id}-error`}
      onClear={!question.required && answer?.rating !== undefined ? () => onChange({}) : undefined}
    >
      <div className="flex flex-wrap gap-1.5">
        {Array.from({ length: max }, (_, index) => index + 1).map((score) => (
          <label key={score} className="cursor-pointer">
            <input
              type="radio"
              name={`${id}-rating`}
              value={score}
              checked={answer?.rating === score}
              aria-invalid={error !== undefined ? true : undefined}
              onChange={() => onChange({ rating: score })}
              className="peer sr-only"
            />
            <span
              className={cn(
                'inline-flex h-10 min-w-10 items-center justify-center rounded-sm border bg-surface px-2 font-mono text-sm tabular-nums text-foreground transition-colors hover:bg-surface-muted',
                'peer-checked:border-primary peer-checked:bg-primary peer-checked:text-primary-foreground',
                'peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary',
                error !== undefined ? 'border-danger' : 'border-border',
              )}
            >
              {score}
            </span>
          </label>
        ))}
      </div>
    </OptionGroup>
  )
}

function QuestionField(props: QuestionFieldProps) {
  const { question, title, answer, error, onChange } = props
  switch (question.kind) {
    case 'single_choice':
    case 'multi_choice':
      return <ChoiceQuestionField {...props} />
    case 'rating':
      return <RatingQuestionField {...props} />
    case 'short_text':
      return (
        <div className="[&_label]:wrap-anywhere [&_label]:whitespace-pre-line">
          <Input
            label={title}
            value={answer?.text ?? ''}
            onChange={(event) => onChange({ text: event.target.value })}
            error={error}
            maxLength={MAX_SHORT_TEXT_LENGTH}
            autoComplete="off"
          />
        </div>
      )
    case 'long_text':
      return (
        <div className="[&_label]:wrap-anywhere [&_label]:whitespace-pre-line">
          <Textarea
            label={title}
            rows={5}
            value={answer?.text ?? ''}
            onChange={(event) => onChange({ text: event.target.value })}
            error={error}
            maxLength={MAX_LONG_TEXT_LENGTH}
          />
        </div>
      )
    case 'label':
      return (
        <p className="max-w-prose text-sm wrap-anywhere whitespace-pre-line text-text-muted">
          {question.prompt}
        </p>
      )
  }
}

function Notice({
  tone,
  title,
  children,
}: {
  readonly tone: 'neutral' | 'success' | 'warning'
  readonly title?: string
  readonly children?: ReactNode
}) {
  return (
    <div
      role="status"
      className={cn(
        'space-y-1 rounded-sm border px-3.5 py-2.5 text-sm',
        tone === 'success' && 'border-success bg-success-soft text-success-foreground',
        tone === 'warning' && 'border-warning bg-warning-soft text-warning-foreground',
        tone === 'neutral' && 'border-border bg-surface-muted text-foreground',
      )}
    >
      {title !== undefined && <p className="font-medium">{title}</p>}
      {children}
    </div>
  )
}

/** What a participant sees: the survey to fill in, or why it cannot be. */
export function FeedbackSurveyForm({ feedback }: { readonly feedback: Feedback }) {
  const { t, locale } = useI18n()
  const formId = useId()
  const nowMs = useNow()
  const activityId = feedback.activity.id
  const query = useFeedbackQuery(activityId)
  const submitMutation = useSubmitFeedbackMutation(activityId)
  const [answers, setAnswers] = useState<FeedbackAnswersDraft>({})
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})
  const [formError, setFormError] = useState<string | null>(null)
  const [justSent, setJustSent] = useState(false)
  // What the notice promises is what gets sent along. Should the setting change
  // while the form is open, the server refuses and the new promise is shown.
  const [anonymous, setAnonymous] = useState(feedback.anonymous)

  // The form that was just sent is much taller than the thanks that replace it,
  // which would otherwise be left above the visible part of the page.
  const thanksRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (justSent) {
      thanksRef.current?.scrollIntoView({ block: 'center' })
      thanksRef.current?.focus({ preventScroll: true })
    }
  }, [justSent])

  const dirty = hasAnswers(answers)
  const guard = useUnsavedChangesGuard(dirty)
  const numbers = questionNumbers(feedback.questions)
  const windowState = feedbackWindowState(feedback, nowMs)

  const errorByCode: Readonly<Record<string, string>> = {
    feedback_not_open: t('activity.feedback.errNotOpen'),
    feedback_closed: t('activity.feedback.errClosed'),
    feedback_already_submitted: t('activity.feedback.errAlreadySubmitted'),
    feedback_anonymity_changed: t('activity.feedback.errAnonymityChanged'),
    feedback_no_questions: t('activity.feedback.noQuestionsStudent'),
    rate_limited: t('activity.feedback.errRateLimited'),
  }

  const change = (questionId: string, answer: FeedbackAnswerDraft) => {
    setAnswers((current) => ({ ...current, [questionId]: answer }))
    setFieldErrors(({ [questionId]: _cleared, ...rest }) => rest)
  }

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setFormError(null)
    setFieldErrors({})
    const parsed = parseAnswers(feedback.questions, answers)
    if (!parsed.ok) {
      setFieldErrors(
        Object.fromEntries(
          parsed.missing.map((questionId) => [questionId, t('activity.feedback.errRequired')]),
        ),
      )
      setFormError(
        parsed.missing.length > 0
          ? t('activity.feedback.errMissing')
          : t('activity.feedback.errNothingAnswered'),
      )
      revealFormError(formId)
      return
    }
    try {
      await submitMutation.mutateAsync({ anonymous, answers: parsed.answers })
      setAnswers({})
      setJustSent(true)
    } catch (cause: unknown) {
      const error = toFormError(cause, {}, errorByCode, locale)
      setFormError(error.message)
      setFieldErrors(
        Object.fromEntries(
          Object.entries(error.fields).map(([field, message]) => [
            ANSWER_FIELD.exec(field)?.[1] ?? field,
            message,
          ]),
        ),
      )
      revealFormError(formId)
      if (cause instanceof ApiError && (cause.status === 409 || cause.status === 400)) {
        const latest = await query.refetch()
        if (latest.data !== undefined) {
          setAnonymous(latest.data.anonymous)
        }
      }
    }
  }

  if (justSent || (feedback.has_responded && !feedback.can_respond && !dirty)) {
    return (
      <div ref={thanksRef} tabIndex={-1} className="space-y-3 outline-none">
        <Notice
          tone="success"
          title={
            justSent
              ? t('activity.feedback.thanksTitle')
              : t('activity.feedback.alreadyRespondedTitle')
          }
        >
          <p>
            {feedback.can_respond
              ? t('activity.feedback.thanksAgain')
              : feedback.allow_multiple
                ? t('activity.feedback.closedNotice')
                : t('activity.feedback.thanksOnce')}
          </p>
        </Notice>
        {feedback.can_respond && (
          <Button onClick={() => setJustSent(false)}>{t('activity.feedback.respondAgain')}</Button>
        )}
      </div>
    )
  }

  // Answers already typed stay on screen even when the survey closes meanwhile.
  if (!feedback.can_respond && !dirty) {
    return (
      <Notice tone={windowState === 'open' ? 'neutral' : 'warning'}>
        <p>
          {windowState === 'not_open'
            ? t('activity.feedback.notOpenNotice')
            : windowState === 'closed'
              ? t('activity.feedback.closedNotice')
              : numbers.size === 0
                ? t('activity.feedback.noQuestionsStudent')
                : t('activity.feedback.participantsOnly')}
        </p>
      </Notice>
    )
  }

  return (
    <section className="space-y-5 rounded-md border border-border bg-surface p-5 shadow-card">
      <h2 className="font-display text-lg font-semibold text-foreground">
        {t('activity.feedback.formHeading')}
      </h2>

      <Notice
        tone="neutral"
        title={
          anonymous
            ? t('activity.feedback.anonymousNoticeTitle')
            : t('activity.feedback.namedNoticeTitle')
        }
      >
        <p className="max-w-prose text-text-muted">
          {anonymous
            ? t('activity.feedback.anonymousNoticeBody')
            : t('activity.feedback.namedNoticeBody')}
        </p>
        {feedback.show_summary_to_students && (
          <p className="max-w-prose text-text-muted">{t('activity.feedback.sharedSummaryNotice')}</p>
        )}
      </Notice>

      <form
        id={formId}
        noValidate
        onSubmit={(event) => void submit(event)}
        className="space-y-7 border-t border-border pt-5"
      >
        {formError !== null && (
          <div data-form-error="">
            <ErrorNotice message={formError} />
          </div>
        )}

        {feedback.questions.map((question) => {
          const number = numbers.get(question.id)
          const title = `${number}. ${question.prompt}${
            question.required ? ` ${t('activity.feedback.requiredSuffix')}` : ''
          }`
          return (
            <QuestionField
              key={question.id}
              question={question}
              title={title}
              answer={answers[question.id]}
              error={fieldErrors[question.id]}
              onChange={(answer) => change(question.id, answer)}
            />
          )
        })}

        <div className="flex flex-wrap items-center gap-3 border-t border-border pt-5">
          <Button
            type="submit"
            variant="primary"
            loading={submitMutation.isPending}
            disabled={!feedback.can_respond}
          >
            {submitMutation.isPending
              ? t('activity.feedback.submitting')
              : t('activity.feedback.submit')}
          </Button>
          <p className="text-xs text-text-muted">
            {feedback.can_respond
              ? t('activity.feedback.submitFinalHint')
              : windowState === 'open'
                ? t('activity.feedback.errAlreadySubmitted')
                : t('activity.feedback.closedNotice')}
          </p>
        </div>
      </form>

      <UnsavedChangesDialog
        open={guard.isConfirming}
        onStay={guard.stay}
        onDiscard={guard.discard}
      />
    </section>
  )
}
