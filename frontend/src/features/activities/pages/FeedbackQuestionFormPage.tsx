import { ChevronDown, ChevronUp, Plus, X } from 'lucide-react'
import { useRef, useState } from 'react'
import { Navigate, useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import {
  Button,
  Checkbox,
  Input,
  RadioGroup,
  Select,
  Textarea,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import {
  draftFromQuestion,
  EMPTY_QUESTION_DRAFT,
  hasOptions,
  MAX_OPTION_LENGTH,
  MAX_OPTIONS,
  MAX_PROMPT_LENGTH,
  MAX_RATING_MAX,
  MIN_OPTIONS,
  MIN_RATING_MAX,
  moveItem,
  parseQuestionDraft,
  QUESTION_KINDS,
} from '../feedback/guards.ts'
import type { FeedbackOptionDraft, FeedbackQuestionDraft } from '../feedback/types.ts'
import { useFeedbackQuery, useFeedbackQuestionMutations } from '../feedback/useFeedbackQueries.ts'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import type { Activity } from '../types.ts'
import {
  activityRoute,
  editFeedbackQuestionRoute,
  invalidField,
  newFeedbackQuestionRoute,
} from '../utils/format.ts'

const RATING_OPTIONS = Array.from(
  { length: MAX_RATING_MAX - MIN_RATING_MAX + 1 },
  (_, index) => {
    const value = String(MIN_RATING_MAX + index)
    return { value, label: value }
  },
)

function OptionsField({
  options,
  errors,
  onChange,
}: {
  readonly options: readonly FeedbackOptionDraft[]
  readonly errors: Readonly<Record<string, string>>
  readonly onChange: (options: readonly FeedbackOptionDraft[]) => void
}) {
  const { t } = useI18n()
  const nextKeyRef = useRef(0)

  const add = () => {
    nextKeyRef.current += 1
    onChange([...options, { key: `opt-new-${nextKeyRef.current}`, label: '' }])
  }
  const move = (index: number, offset: -1 | 1) => {
    const next = moveItem(options, index, offset)
    if (next !== null) {
      onChange(next)
    }
  }

  return (
    <fieldset className="space-y-3 border-t border-border pt-5">
      <legend className="float-start text-sm font-semibold text-foreground">
        {t('activity.feedback.optionsLegend')}
      </legend>
      <p className="clear-both text-xs text-text-muted">{t('activity.feedback.optionsHint')}</p>

      {errors['options'] !== undefined && (
        <p role="alert" className="text-xs font-medium text-danger">
          {errors['options']}
        </p>
      )}

      <ul className="space-y-3">
        {options.map((option, index) => (
          <li
            key={option.key}
            className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end"
          >
            <Input
              label={t('activity.feedback.optionLabel', { number: index + 1 })}
              name={`options[${index}].label`}
              value={option.label}
              onChange={(event) =>
                onChange(
                  options.map((item, i) =>
                    i === index ? { ...item, label: event.target.value } : item,
                  ),
                )
              }
              placeholder={t('activity.feedback.optionPlaceholder')}
              error={errors[`options[${index}].label`]}
              maxLength={MAX_OPTION_LENGTH}
              autoComplete="off"
              required
            />
            <div className="flex items-center justify-end gap-0.5 pb-0.5">
              <Button
                variant="ghost"
                size="sm"
                disabled={index === 0}
                aria-label={t('activity.feedback.moveOptionUp', { number: index + 1 })}
                onClick={() => move(index, -1)}
              >
                <ChevronUp className="h-4 w-4" aria-hidden="true" />
              </Button>
              <Button
                variant="ghost"
                size="sm"
                disabled={index === options.length - 1}
                aria-label={t('activity.feedback.moveOptionDown', { number: index + 1 })}
                onClick={() => move(index, 1)}
              >
                <ChevronDown className="h-4 w-4" aria-hidden="true" />
              </Button>
              <Button
                variant="ghost-danger"
                size="sm"
                disabled={options.length <= MIN_OPTIONS}
                aria-label={t('activity.feedback.removeOption', { number: index + 1 })}
                onClick={() => onChange(options.filter((_, i) => i !== index))}
              >
                <X className="h-4 w-4" aria-hidden="true" />
              </Button>
            </div>
          </li>
        ))}
      </ul>

      <Button size="sm" disabled={options.length >= MAX_OPTIONS} onClick={add}>
        <Plus className="h-4 w-4" aria-hidden="true" />
        <span>{t('activity.feedback.addOption')}</span>
      </Button>
    </fieldset>
  )
}

function QuestionForm({
  activity,
  questionId,
  hasResponses,
  initial,
  breadcrumbs,
}: {
  readonly activity: Activity
  readonly questionId?: string
  readonly hasResponses: boolean
  readonly initial: FeedbackQuestionDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}) {
  const { t } = useI18n()
  const { create, update } = useFeedbackQuestionMutations(activity.id)
  const [draft, setDraft] = useState(initial)
  const editing = questionId !== undefined
  const change = (changes: Partial<FeedbackQuestionDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const submit = async (): Promise<string> => {
    const parsed = parseQuestionDraft(draft)
    if (!parsed.ok) {
      const { problem } = parsed
      throw invalidField(
        problem.field,
        problem.kind === 'prompt_required'
          ? t('activity.feedback.promptRequired')
          : problem.kind === 'min_options'
            ? t('activity.feedback.errMinOptions')
            : t('activity.feedback.errEmptyOption', { number: problem.number }),
      )
    }
    if (editing) {
      await update.mutateAsync({ questionId, body: parsed.input })
    } else {
      await create.mutateAsync(parsed.input)
    }
    return activityRoute(activity)
  }

  const isLabel = draft.kind === 'label'
  return (
    <FormPage
      title={
        editing
          ? t('activity.feedback.questionFormEditTitle')
          : t('activity.feedback.questionFormCreateTitle')
      }
      description={t('activity.feedback.questionFormDesc', { activity: activity.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      isDirty={hasChanges(draft, initial)}
      submitLabel={editing ? t('common.saveChanges') : t('activity.feedback.addQuestion')}
      errorByStatus={{
        403: t('activity.feedback.questionForbidden'),
        404: t('activity.feedback.questionNotFoundBody'),
      }}
      errorByCode={{
        feedback_question_has_answers: t('activity.feedback.errQuestionAnswered'),
        feedback_too_many_questions: t('activity.feedback.errTooManyQuestions'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          {editing && hasResponses && (
            <p className="max-w-prose text-sm text-text-muted">
              {t('activity.feedback.answersLockNotice')}
            </p>
          )}
          <RadioGroup
            legend={t('activity.feedback.kindLegend')}
            name="kind"
            value={draft.kind}
            options={QUESTION_KINDS.map((kind) => ({
              value: kind,
              label: t(`activity.feedback.kind_${kind}`),
              hint: t(`activity.feedback.kindHint_${kind}`),
            }))}
            onChange={(kind) => change({ kind })}
          />

          <Textarea
            label={
              isLabel ? t('activity.feedback.labelPromptLabel') : t('activity.feedback.promptLabel')
            }
            name="prompt"
            rows={3}
            value={draft.prompt}
            onChange={(event) => change({ prompt: event.target.value })}
            placeholder={
              isLabel
                ? t('activity.feedback.labelPromptPlaceholder')
                : t('activity.feedback.promptPlaceholder')
            }
            error={errors['prompt'] ?? errors['kind']}
            maxLength={MAX_PROMPT_LENGTH}
            required
          />

          {!isLabel && (
            <Checkbox
              label={t('activity.feedback.requiredLabel')}
              checked={draft.required}
              onChange={(event) => change({ required: event.target.checked })}
            />
          )}

          {draft.kind === 'rating' && (
            <Select
              label={t('activity.feedback.ratingMaxLabel')}
              hint={t('activity.feedback.ratingMaxHint')}
              name="rating_max"
              value={draft.ratingMax}
              options={RATING_OPTIONS}
              onChange={(event) => change({ ratingMax: event.target.value })}
              error={errors['rating_max']}
            />
          )}

          {hasOptions(draft.kind) && (
            <OptionsField
              options={draft.options}
              errors={errors}
              onChange={(options) => change({ options })}
            />
          )}
        </>
      )}
    </FormPage>
  )
}

function QuestionFormLoader({
  courseId,
  activityId,
  questionId,
}: {
  readonly courseId: string
  readonly activityId: string
  readonly questionId: string | undefined
}) {
  const { t } = useI18n()
  const editing = questionId !== undefined
  const title = editing
    ? t('activity.feedback.questionFormEditTitle')
    : t('activity.feedback.questionFormCreateTitle')
  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })

  const query = useFeedbackQuery(activityId)
  const access = useActivityManagedCourse(courseId)
  // Taken once, from a read made now: later refetches leave the open form alone.
  const [initial, setInitial] = useState<FeedbackQuestionDraft | null>(
    editing ? null : EMPTY_QUESTION_DRAFT,
  )
  const feedback = query.data
  const question = feedback?.questions.find((item) => item.id === questionId)
  if (initial === null && question !== undefined && query.isFetchedAfterMount && !query.isError) {
    setInitial(draftFromQuestion(question))
  }

  if (feedback === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={query.isError ? query.error : undefined}
        onRetry={() => void query.refetch()}
        loadingLabel={t('activity.feedback.loading')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  const { activity } = feedback
  if (activity.course_id !== courseId) {
    return (
      <Navigate
        to={
          editing
            ? editFeedbackQuestionRoute(activity.course_id, activity.id, questionId)
            : newFeedbackQuestionRoute(activity.course_id, activity.id)
        }
        replace
      />
    )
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

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: activity.title, to: activityRoute(activity) },
    { label: title },
  ]

  if (initial === null) {
    const missing = query.isFetchedAfterMount && !query.isError
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={fallbackPath}
        width="wide"
        error={query.isError ? query.error : undefined}
        onRetry={() => void query.refetch()}
        loadingLabel={t('activity.feedback.loading')}
        message={
          missing
            ? {
                title: t('activity.feedback.questionNotFoundTitle'),
                body: t('activity.feedback.questionNotFoundBody'),
              }
            : undefined
        }
      />
    )
  }

  return (
    <QuestionForm
      activity={activity}
      questionId={questionId}
      hasResponses={(feedback.response_count ?? 0) > 0}
      initial={initial}
      breadcrumbs={breadcrumbs}
    />
  )
}

/** Dedicated full-page form to add or edit one question of a feedback survey. */
export function FeedbackQuestionFormPage() {
  const { courseId = '', activityId = '', questionId } = useParams()
  // Keyed so that a draft never carries over between questions.
  return (
    <QuestionFormLoader
      key={`${activityId}:${questionId ?? 'new'}`}
      courseId={courseId}
      activityId={activityId}
      questionId={questionId}
    />
  )
}
