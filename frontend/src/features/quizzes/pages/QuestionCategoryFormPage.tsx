import { useCallback, useMemo, useState } from 'react'
import { Navigate, useParams, useSearchParams } from 'react-router'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { uploadCourseMedia } from '../../activities/api.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { invalidField } from '../../activities/utils/format.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb, courseRoute } from '../../courses/utils/routes.ts'
import {
  useQuestionCategoriesQuery,
  useQuestionCategoryMutations,
} from '../hooks/useQuizQueries.ts'
import type { QuestionCategory } from '../types.ts'
import { bankMoveErrors } from '../utils/bankErrors.ts'
import {
  collectDescendantIds,
  flattenQuestionCategories,
  questionCategorySelectOptions,
} from '../utils/questionCategories.ts'
import { QUESTIONS_TAB } from '../utils/routes.ts'

interface CategoryDraft {
  readonly name: string
  readonly parentId: string
  readonly description: string
  readonly position: string
}

interface CategoryFormProps {
  readonly courseId: string
  readonly courseMaxUploadBytes: number
  readonly existing: QuestionCategory | null
  readonly categories: readonly QuestionCategory[]
  readonly initial: CategoryDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function CategoryForm({
  courseId,
  courseMaxUploadBytes,
  existing,
  categories,
  initial,
  breadcrumbs,
}: CategoryFormProps) {
  const { t } = useI18n()
  const { create, update } = useQuestionCategoryMutations(courseId)
  const [draft, setDraft] = useState<CategoryDraft>(initial)
  const creating = existing === null
  const isDefault = existing?.is_default ?? false
  const bankUrl = courseRoute(courseId, QUESTIONS_TAB)

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(courseId, file)
      return { url: uploaded.url }
    },
    [courseId],
  )

  const parentOptions = useMemo(() => {
    const nodes = flattenQuestionCategories(categories)
    const excludeIds = existing !== null ? collectDescendantIds(categories, existing.id) : undefined
    return [
      { value: '', label: t('quiz.categories.parentRoot') },
      ...questionCategorySelectOptions(nodes, { excludeIds }),
    ]
  }, [categories, existing, t])

  const submit = async (): Promise<string> => {
    const trimmedName = draft.name.trim()
    if (trimmedName === '') {
      throw invalidField('name', t('quiz.categories.nameRequired'))
    }
    const parsedPosition = Number(draft.position.trim() === '' ? '0' : draft.position)
    if (!Number.isInteger(parsedPosition) || parsedPosition < 0) {
      throw invalidField('position', t('quiz.categories.positionInvalid'))
    }

    if (existing === null) {
      const created = await create.mutateAsync({
        name: trimmedName,
        ...(draft.parentId !== '' ? { parent_id: draft.parentId } : {}),
        description: draft.description,
        position: parsedPosition,
      })
      return `${bankUrl}&category_id=${encodeURIComponent(created.id)}`
    }

    await update.mutateAsync({
      categoryId: existing.id,
      body: {
        name: trimmedName,
        ...(!isDefault ? { parent_id: draft.parentId !== '' ? draft.parentId : null } : {}),
        description: draft.description,
        position: parsedPosition,
      },
    })
    return `${bankUrl}&category_id=${encodeURIComponent(existing.id)}`
  }

  return (
    <FormPage
      title={creating ? t('quiz.categories.createTitle') : t('quiz.categories.editTitle')}
      description={creating ? t('quiz.categories.createDesc') : t('quiz.categories.editDesc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={bankUrl}
      width="default"
      isDirty={hasChanges(draft, initial)}
      submitLabel={creating ? t('quiz.categories.createSubmit') : t('common.saveChanges')}
      errorByCode={{
        question_category_name_taken: t('quiz.categories.nameTaken'),
        ...bankMoveErrors('moveCategory', t),
      }}
      errorByStatus={{ 403: t('quiz.categories.forbidden') }}
      onSubmit={submit}
    >
      {(errors) => (
        <FormSection title={t('quiz.categories.sectionDetails')}>
          <Input
            label={t('quiz.categories.nameLabel')}
            name="name"
            value={draft.name}
            placeholder={t('quiz.categories.namePlaceholder')}
            onChange={(event) =>
              setDraft((current) => ({ ...current, name: event.target.value }))
            }
            error={errors['name']}
            maxLength={150}
            autoComplete="off"
            required
          />

          <Select
            label={t('quiz.categories.parentLabel')}
            name="parent_id"
            value={isDefault ? '' : draft.parentId}
            options={parentOptions}
            disabled={isDefault}
            hint={isDefault ? t('quiz.categories.parentDefaultHint') : undefined}
            onChange={(event) =>
              setDraft((current) => ({ ...current, parentId: event.target.value }))
            }
            error={errors['parent_id']}
          />

          <RichTextEditor
            label={t('quiz.categories.descriptionLabel')}
            value={draft.description}
            onChange={(description) =>
              setDraft((current) => ({ ...current, description }))
            }
            placeholder={t('quiz.categories.descriptionPlaceholder')}
            error={errors['description']}
            onImageUpload={handleImageUpload}
            imageMaxBytes={courseMaxUploadBytes}
          />

          <Input
            label={t('quiz.categories.positionLabel')}
            name="position"
            type="number"
            min={0}
            step={1}
            mono
            value={draft.position}
            hint={t('quiz.categories.positionHint')}
            onChange={(event) =>
              setDraft((current) => ({ ...current, position: event.target.value }))
            }
            error={errors['position']}
            className="sm:max-w-44"
          />
        </FormSection>
      )}
    </FormPage>
  )
}

/**
 * Dedicated full page for creating or editing a course question bank category
 * (with `useBlocker` unsaved-changes protection and `<RichTextEditor/>`).
 */
export function QuestionCategoryFormPage() {
  const { t } = useI18n()
  const { courseId = '', categoryId } = useParams<{ courseId: string; categoryId?: string }>()
  const [searchParams] = useSearchParams()
  const preselectedParentId = searchParams.get('parent_id') ?? ''

  const creating = categoryId === undefined
  const title = creating ? t('quiz.categories.createTitle') : t('quiz.categories.editTitle')
  const access = useTeachingCourse(courseId, 'quiz:manage', t('quiz.categories.forbidden'))
  const categoriesQuery = useQuestionCategoriesQuery(
    courseId,
    courseId !== '' && access.unavailable === undefined,
  )

  if (courseId === '') {
    return <Navigate to="/courses" replace />
  }

  const bank = courseRoute(courseId, QUESTIONS_TAB)

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={bank}
        width="default"
        {...access.unavailable}
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: t('quiz.bank.title'), to: bank },
    { label: title },
  ]

  if (categoriesQuery.isPending || categoriesQuery.isError) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={bank}
        width="default"
        error={categoriesQuery.isError ? categoriesQuery.error : undefined}
        onRetry={() => void categoriesQuery.refetch()}
        loadingLabel={t('quiz.categories.loading')}
        forbidden={{ title: t('formPage.forbiddenTitle'), body: t('quiz.categories.forbidden') }}
      />
    )
  }

  const categories = categoriesQuery.data.items
  if (!creating) {
    const existing = categories.find((cat) => cat.id === categoryId)
    if (existing === undefined) {
      return (
        <FormPageUnavailable
          title={t('quiz.categories.notFoundTitle')}
          breadcrumbs={breadcrumbs}
          fallbackPath={bank}
          width="default"
          message={{
            title: t('quiz.categories.notFoundTitle'),
            body: t('quiz.categories.notFoundBody'),
          }}
        />
      )
    }
    const initial: CategoryDraft = {
      name: existing.name,
      parentId: existing.parent_id ?? '',
      description: existing.description,
      position: String(existing.position),
    }
    return (
      <CategoryForm
        key={existing.id}
        courseId={courseId}
        courseMaxUploadBytes={access.course.max_upload_bytes}
        existing={existing}
        categories={categories}
        initial={initial}
        breadcrumbs={breadcrumbs}
      />
    )
  }

  const validParentId = categories.some((cat) => cat.id === preselectedParentId)
    ? preselectedParentId
    : ''
  const initial: CategoryDraft = {
    name: '',
    parentId: validParentId,
    description: '',
    position: '0',
  }
  return (
    <CategoryForm
      key={`new-${validParentId}`}
      courseId={courseId}
      courseMaxUploadBytes={access.course.max_upload_bytes}
      existing={null}
      categories={categories}
      initial={initial}
      breadcrumbs={breadcrumbs}
    />
  )
}
