import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useMemo, useRef, useState } from 'react'
import { Navigate, useParams, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Input, RadioGroup, Select } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { uploadCourseMedia } from '../../activities/api.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb, courseRoute } from '../../courses/utils/routes.ts'
import { getQuiz, setQuizQuestions } from '../api.ts'
import { QuestionPayloadFields } from '../components/QuestionPayloadFields.tsx'
import {
  quizKeys,
  useQuestionCategoriesQuery,
  useQuestionMutations,
  useQuestionQuery,
} from '../hooks/useQuizQueries.ts'
import type { Question, QuestionCategory, QuestionKind } from '../types.ts'
import { bankMoveErrors } from '../utils/bankErrors.ts'
import { getQuestionKindHint, getQuestionKindLabel } from '../utils/format.ts'
import {
  flattenQuestionCategories,
  questionCategorySelectOptions,
} from '../utils/questionCategories.ts'
import {
  draftFromQuestion,
  EMPTY_QUESTION_DRAFT,
  toCreateQuestion,
  toUpdateQuestion,
} from '../utils/questionDraft.ts'
import type { QuestionDraft } from '../utils/questionDraft.ts'
import { weightedKindChanges } from '../utils/weightedOptions.ts'
import { orderedSections } from '../utils/quizSections.ts'
import { appendSlots, fixedSlotInput, orderedSlots, toSlotInputs } from '../utils/quizSlots.ts'
import {
  editQuestionRoute,
  QUESTIONS_TAB,
  QUIZ_SECTION_PARAM,
  quizTabRoute,
  RETURN_TO_QUIZ_PARAM,
} from '../utils/routes.ts'

const QUESTION_KINDS: readonly QuestionKind[] = [
  'mcq',
  'weighted_mcq',
  'multi_select',
  'true_false',
  'short_answer',
  'essay',
]

interface QuestionFormProps {
  readonly courseId: string
  readonly courseMaxUploadBytes: number
  readonly categories: readonly QuestionCategory[]
  /** Null adds a question. */
  readonly question: Question | null
  readonly initial: QuestionDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
  /** A new question joins this quiz once saved, and the form returns to it. */
  readonly returnToQuizId?: string
  /** The sub-test of that quiz the question goes into; without one, outside any. */
  readonly quizSectionId?: string
}

function QuestionForm({
  courseId,
  courseMaxUploadBytes,
  categories,
  question,
  initial,
  breadcrumbs,
  returnToQuizId,
  quizSectionId,
}: QuestionFormProps) {
  const { t, locale } = useI18n()
  const client = useQueryClient()
  const { create, update } = useQuestionMutations(courseId)
  const [draft, setDraft] = useState(initial)
  // A question saved to the bank whose adding to the quiz failed: saving
  // again updates it rather than writing it twice.
  const created = useRef<Question | null>(null)
  const creating = question === null
  const bank =
    returnToQuizId !== undefined
      ? quizTabRoute(courseId, returnToQuizId, 'questions')
      : courseRoute(courseId, QUESTIONS_TAB)
  const change = (changes: Partial<QuestionDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(courseId, file)
      return { url: uploaded.url }
    },
    [courseId],
  )

  const categoryOptions = useMemo(() => {
    const nodes = flattenQuestionCategories(categories)
    return questionCategorySelectOptions(nodes)
  }, [categories])

  const kindOptions: readonly RadioOption<QuestionKind>[] = QUESTION_KINDS.map((kind) => ({
    value: kind,
    label: getQuestionKindLabel(kind, locale),
    hint: getQuestionKindHint(kind, locale),
  }))

  /** Saves the new question, then lists it last in the quiz, as the quiz is now. */
  const submitToQuiz = async (quizId: string): Promise<string> => {
    let saved = created.current
    if (saved === null) {
      const quiz = await getQuiz(quizId)
      if (quiz.questions_locked === true) {
        throw new ApiError(409, 'quiz_has_attempts', 'The quiz has attempts.')
      }
      saved = await create.mutateAsync(toCreateQuestion(draft, locale))
    } else {
      saved = await update.mutateAsync({ id: saved.id, body: toUpdateQuestion(draft, locale) })
    }
    created.current = saved
    try {
      const quiz = await getQuiz(quizId)
      const listed = orderedSlots(quiz.questions ?? [])
      if (!listed.some((slot) => slot.question_id === saved.id)) {
        await setQuizQuestions(quizId, {
          questions: appendSlots(
            toSlotInputs(listed),
            [fixedSlotInput(saved.id, saved.default_points)],
            {
              sectionId: quizSectionId ?? null,
              order: orderedSections(quiz.sections).map((section) => section.id),
            },
          ),
        })
      }
    } catch (cause: unknown) {
      throw new ApiError(
        cause instanceof ApiError ? cause.status : 0,
        'quiz_add_failed',
        'The question was saved but not added to the quiz.',
      )
    } finally {
      await client.invalidateQueries({ queryKey: quizKeys.detail(quizId) })
    }
    return quizTabRoute(courseId, quizId, 'questions')
  }

  const submit = async (): Promise<string> => {
    if (question === null && returnToQuizId !== undefined) {
      return submitToQuiz(returnToQuizId)
    }
    if (question === null) {
      await create.mutateAsync(toCreateQuestion(draft, locale))
    } else {
      await update.mutateAsync({ id: question.id, body: toUpdateQuestion(draft, locale) })
    }
    return draft.categoryId !== ''
      ? `${bank}&category_id=${encodeURIComponent(draft.categoryId)}`
      : bank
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
      errorByCode={{
        quiz_has_attempts: t('quiz.questionsTab.errQuizLocked'),
        quiz_add_failed: t('quiz.questionsTab.errAddAfterCreate'),
        ...bankMoveErrors('editQuestion', t),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <FormSection title={t('quiz.questionDialog.sectionQuestion')}>
            {categoryOptions.length > 0 && (
              <Select
                label={t('quiz.questionDialog.categoryLabel')}
                name="category_id"
                value={draft.categoryId}
                options={categoryOptions}
                hint={t('quiz.questionDialog.categoryHint')}
                onChange={(event) => change({ categoryId: event.target.value })}
                error={errors['category_id']}
                className="sm:max-w-md"
              />
            )}

            {creating ? (
              <RadioGroup
                legend={t('quiz.questionDialog.kindLegend')}
                name="kind"
                value={draft.kind}
                options={kindOptions}
                onChange={(kind) => change({ kind, ...weightedKindChanges(draft, kind) })}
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

            <RichTextEditor
              label={t('quiz.questionDialog.promptLabel')}
              value={draft.prompt}
              onChange={(prompt) => change({ prompt })}
              placeholder={t('quiz.questionDialog.promptPlaceholder')}
              hint={t('quiz.questionDialog.promptHint')}
              error={errors['prompt']}
              onImageUpload={handleImageUpload}
              imageMaxBytes={courseMaxUploadBytes}
            />
          </FormSection>

          <FormSection
            title={t('quiz.questionDialog.sectionAnswer')}
            // A new question shows this hint beside its kind already.
            description={creating ? undefined : getQuestionKindHint(draft.kind, locale)}
            divided
          >
            <QuestionPayloadFields
              draft={draft}
              onChange={change}
              errors={errors}
              onImageUpload={handleImageUpload}
              imageMaxBytes={courseMaxUploadBytes}
            />
          </FormSection>

          <FormSection title={t('quiz.questionDialog.sectionScoring')} divided>
            <RichTextEditor
              label={t('quiz.questionDialog.explanationLabel')}
              value={draft.explanation}
              onChange={(explanation) => change({ explanation })}
              placeholder={t('quiz.questionDialog.explanationPlaceholder')}
              hint={t('quiz.questionDialog.explanationHint')}
              error={errors['payload.explanation']}
              onImageUpload={handleImageUpload}
              imageMaxBytes={courseMaxUploadBytes}
            />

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
  courseMaxUploadBytes,
  categories,
  questionId,
  breadcrumbs,
}: {
  readonly courseId: string
  readonly courseMaxUploadBytes: number
  readonly categories: readonly QuestionCategory[]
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
    const defaultCatId = categories.find((cat) => cat.is_default)?.id ?? ''
    const base = draftFromQuestion(query.data)
    setTaken({
      question: query.data,
      initial: {
        ...base,
        categoryId: base.categoryId !== '' ? base.categoryId : defaultCatId,
      },
    })
  }

  if (taken !== null) {
    if (taken.question.course_id !== courseId) {
      return <Navigate to={editQuestionRoute(taken.question.course_id, questionId)} replace />
    }
    return (
      <QuestionForm
        courseId={courseId}
        courseMaxUploadBytes={courseMaxUploadBytes}
        categories={categories}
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
  const [searchParams] = useSearchParams()
  const preselectedCategoryId = searchParams.get('category_id') ?? ''
  const returnToQuizId = searchParams.get(RETURN_TO_QUIZ_PARAM) ?? undefined
  const quizSectionId = searchParams.get(QUIZ_SECTION_PARAM) ?? undefined

  const access = useTeachingCourse(courseId, 'quiz:manage', t('quiz.bank.forbidden'))
  const creating = questionId === undefined
  const title = creating ? t('quiz.questionDialog.createTitle') : t('quiz.questionDialog.editTitle')
  const forQuiz = creating && returnToQuizId !== undefined && returnToQuizId !== ''
  const bank = forQuiz
    ? quizTabRoute(courseId, returnToQuizId, 'questions')
    : courseRoute(courseId, QUESTIONS_TAB)
  const categoriesQuery = useQuestionCategoriesQuery(
    courseId,
    courseId !== '' && access.unavailable === undefined,
  )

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
    { label: forQuiz ? t('quiz.editor.title') : t('quiz.bank.title'), to: bank },
    { label: title },
  ]

  if (categoriesQuery.isPending || categoriesQuery.isError) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={bank}
        width="wide"
        error={categoriesQuery.isError ? categoriesQuery.error : undefined}
        onRetry={() => void categoriesQuery.refetch()}
        loadingLabel={t('quiz.categories.loading')}
        forbidden={{ title: t('formPage.forbiddenTitle'), body: t('quiz.bank.forbidden') }}
      />
    )
  }

  const categories = categoriesQuery.data.items
  if (creating) {
    const resolvedCategoryId =
      (preselectedCategoryId !== '' && categories.some((cat) => cat.id === preselectedCategoryId)
        ? preselectedCategoryId
        : undefined) ??
      categories.find((cat) => cat.is_default)?.id ??
      categories[0]?.id ??
      ''
    const initial: QuestionDraft = {
      ...EMPTY_QUESTION_DRAFT,
      categoryId: resolvedCategoryId,
    }
    return (
      <QuestionForm
        key={`new-${resolvedCategoryId}`}
        courseId={courseId}
        courseMaxUploadBytes={access.course.max_upload_bytes}
        categories={categories}
        question={null}
        initial={initial}
        breadcrumbs={breadcrumbs}
        {...(forQuiz ? { returnToQuizId, quizSectionId } : {})}
      />
    )
  }
  // Keyed so that the form never carries over between questions.
  return (
    <QuestionEditor
      key={questionId}
      courseId={courseId}
      courseMaxUploadBytes={access.course.max_upload_bytes}
      categories={categories}
      questionId={questionId}
      breadcrumbs={breadcrumbs}
    />
  )
}
