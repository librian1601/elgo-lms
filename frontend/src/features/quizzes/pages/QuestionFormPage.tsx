import { useState } from 'react'
import { Navigate, useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Input, RadioGroup, Textarea } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb, courseRoute } from '../../courses/utils/routes.ts'
import { QuestionPayloadFields } from '../components/QuestionPayloadFields.tsx'
import { useQuestionMutations, useQuestionQuery } from '../hooks/useQuizQueries.ts'
import type { Question, QuestionKind } from '../types.ts'
import { getQuestionKindHint, getQuestionKindLabel } from '../utils/format.ts'
import {
  draftFromQuestion,
  EMPTY_QUESTION_DRAFT,
  toCreateQuestion,
  toUpdateQuestion,
} from '../utils/questionDraft.ts'
import type { QuestionDraft } from '../utils/questionDraft.ts'
import { editQuestionRoute, QUESTIONS_TAB } from '../utils/routes.ts'

const QUESTION_KINDS: readonly QuestionKind[] = [
  'mcq',
  'multi_select',
  'true_false',
  'short_answer',
  'essay',
]

interface QuestionFormProps {
  readonly courseId: string
  /** Null adds a question. */
  readonly question: Question | null
  readonly initial: QuestionDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function QuestionForm({ courseId, question, initial, breadcrumbs }: QuestionFormProps) {
  const { t, locale } = useI18n()
  const { create, update } = useQuestionMutations(courseId)
  const [draft, setDraft] = useState(initial)
  const creating = question === null
  const bank = courseRoute(courseId, QUESTIONS_TAB)
  const change = (changes: Partial<QuestionDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const kindOptions: readonly RadioOption<QuestionKind>[] = QUESTION_KINDS.map((kind) => ({
    value: kind,
    label: getQuestionKindLabel(kind, locale),
    hint: getQuestionKindHint(kind, locale),
  }))

  const submit = async (): Promise<string> => {
    if (question === null) {
      await create.mutateAsync(toCreateQuestion(draft, locale))
    } else {
      await update.mutateAsync({ id: question.id, body: toUpdateQuestion(draft, locale) })
    }
    return bank
  }

  return (
    <FormPage
      title={
        creating ? t('quiz.questionDialog.createTitle') : t('quiz.questionDialog.editTitle')
      }
      description={
        creating ? t('quiz.questionDialog.createDesc') : t('quiz.questionDialog.editDesc')
      }
      breadcrumbs={breadcrumbs}
      fallbackPath={bank}
      width="wide"
      isDirty={hasChanges(draft, initial)}
      submitLabel={creating ? t('quiz.questionDialog.createSubmit') : t('common.saveChanges')}
      errorByStatus={{ 403: t('quiz.bank.deleteForbidden') }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <FormSection title={t('quiz.questionDialog.sectionQuestion')}>
            {creating ? (
              <RadioGroup
                legend={t('quiz.questionDialog.kindLegend')}
                name="kind"
                value={draft.kind}
                options={kindOptions}
                onChange={(kind) => change({ kind })}
              />
            ) : (
              <p className="text-sm text-text-muted">
                {t('quiz.questionDialog.kindPrefix')}{' '}
                <span className="font-medium text-foreground">
                  {getQuestionKindLabel(draft.kind, locale)}
                </span>
                . {t('quiz.questionDialog.kindImmutable')}
              </p>
            )}
            <Textarea
              label={t('quiz.questionDialog.promptLabel')}
              name="prompt"
              rows={8}
              value={draft.prompt}
              onChange={(event) => change({ prompt: event.target.value })}
              error={errors['prompt']}
              maxLength={20000}
              required
            />
          </FormSection>

          <FormSection
            title={t('quiz.questionDialog.sectionAnswer')}
            // A new question shows this hint beside its kind already.
            description={creating ? undefined : getQuestionKindHint(draft.kind, locale)}
            divided
          >
            <QuestionPayloadFields draft={draft} onChange={change} errors={errors} />
          </FormSection>

          <FormSection title={t('quiz.questionDialog.sectionScoring')} divided>
            <div className="grid gap-4 sm:grid-cols-[10rem_minmax(0,1fr)]">
              <Input
                label={t('quiz.questionDialog.defaultPointsLabel')}
                name="default_points"
                inputMode="decimal"
                mono
                value={draft.points}
                onChange={(event) => change({ points: event.target.value })}
                error={errors['default_points']}
                autoComplete="off"
                required
              />
              <Input
                label={t('quiz.questionDialog.tagsLabel')}
                name="tags"
                hint={t('quiz.questionDialog.tagsHint')}
                value={draft.tags}
                onChange={(event) => change({ tags: event.target.value })}
                error={errors['tags']}
                autoComplete="off"
                spellCheck={false}
              />
            </div>
          </FormSection>
        </>
      )}
    </FormPage>
  )
}

/** Loads the question first, so that an old cached copy is never saved back. */
function QuestionEditor({
  courseId,
  questionId,
  breadcrumbs,
}: {
  readonly courseId: string
  readonly questionId: string
  readonly breadcrumbs: readonly FormPageCrumb[]
}) {
  const { t } = useI18n()
  const query = useQuestionQuery(questionId)
  // Taken once, from a read made now. Later refetches, failed ones included,
  // leave the open form alone.
  const [taken, setTaken] = useState<{
    readonly question: Question
    readonly initial: QuestionDraft
  } | null>(null)

  if (taken === null && query.isFetchedAfterMount && !query.isError && query.data !== undefined) {
    setTaken({ question: query.data, initial: draftFromQuestion(query.data) })
  }

  if (taken !== null) {
    if (taken.question.course_id !== courseId) {
      return <Navigate to={editQuestionRoute(taken.question.course_id, questionId)} replace />
    }
    return (
      <QuestionForm
        courseId={courseId}
        question={taken.question}
        initial={taken.initial}
        breadcrumbs={breadcrumbs}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={t('quiz.questionDialog.editTitle')}
      breadcrumbs={breadcrumbs}
      fallbackPath={courseRoute(courseId, QUESTIONS_TAB)}
      width="wide"
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('quiz.questionDialog.loading')}
      forbidden={{ title: t('formPage.forbiddenTitle'), body: t('quiz.bank.forbidden') }}
      notFound={{
        title: t('quiz.questionDialog.notFoundTitle'),
        body: t('quiz.questionDialog.notFoundBody'),
      }}
    />
  )
}

/** Adds a question to a course's bank, or edits one: /questions/new, /questions/:id/edit. */
export function QuestionFormPage() {
  const { t } = useI18n()
  const { courseId = '', questionId } = useParams()
  const access = useTeachingCourse(courseId, 'quiz:manage', t('quiz.bank.forbidden'))
  const creating = questionId === undefined
  const title = creating ? t('quiz.questionDialog.createTitle') : t('quiz.questionDialog.editTitle')
  const bank = courseRoute(courseId, QUESTIONS_TAB)

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={bank}
        width="wide"
        {...access.unavailable}
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: t('quiz.bank.title'), to: bank },
    { label: title },
  ]

  if (creating) {
    return (
      <QuestionForm
        courseId={courseId}
        question={null}
        initial={EMPTY_QUESTION_DRAFT}
        breadcrumbs={breadcrumbs}
      />
    )
  }
  // Keyed so that the form never carries over between questions.
  return (
    <QuestionEditor
      key={questionId}
      courseId={courseId}
      questionId={questionId}
      breadcrumbs={breadcrumbs}
    />
  )
}
