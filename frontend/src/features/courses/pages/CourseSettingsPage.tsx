import { useMemo, useState } from 'react'
import { useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { CourseFormBody } from '../components/CourseFields.tsx'
import { CourseTransferSection } from '../components/CourseTransferSection.tsx'
import { FormPage } from '../components/FormPage.tsx'
import { FormPageUnavailable } from '../components/FormPageUnavailable.tsx'
import { useManagedCourse } from '../hooks/useCourseFormAccess.ts'
import { useCreatableCategories } from '../hooks/useCoursePermissions.ts'
import { useCategoriesQuery, useCourseMutations } from '../hooks/useCourseQueries.ts'
import type { Course } from '../types.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import {
  buildUpdateCourseRequest,
  draftFromCourse,
  isCourseDraftDirty,
  validateCourseDraft,
} from '../utils/courseDraft.ts'
import type { CourseDraftErrorKey, CourseFormDraft } from '../utils/courseDraft.ts'
import { courseCrumb, courseRoute } from '../utils/routes.ts'

const DRAFT_ERROR_KEYS: Readonly<Record<CourseDraftErrorKey, TranslationKey>> = {
  title_required: 'course.form.errTitleRequired',
  short_name_required: 'course.form.errShortNameRequired',
  code_required: 'course.form.errCodeRequired',
  category_required: 'course.form.errCategoryRequired',
  end_date_required: 'course.form.errEndDateRequired',
  end_date_before_start: 'course.form.errEndDateBeforeStart',
  max_students_invalid: 'course.form.errMaxStudentsInvalid',
}

interface CourseSettingsFormProps {
  readonly course: Course
  readonly categories: readonly CategoryNode[]
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function CourseSettingsForm({ course: current, categories, breadcrumbs }: CourseSettingsFormProps) {
  const { t } = useI18n()
  // Keep the snapshot as the form opened so background refetches never clobber edits.
  const [course] = useState(current)
  const { update, uploadImage, deleteImage } = useCourseMutations(course.id)
  const creatable = useCreatableCategories(categories)
  // Moving needs course:create at the destination; staying is always offered.
  const options = categories.filter(
    (node) => node.category.id === course.category_id || creatable.includes(node),
  )

  const [initial] = useState<CourseFormDraft>(() => draftFromCourse(course))
  const [draft, setDraft] = useState<CourseFormDraft>(initial)

  const change = (patch: Partial<CourseFormDraft>) =>
    setDraft((previous) => ({ ...previous, ...patch }))

  const submit = async (): Promise<string> => {
    const clientErrors = validateCourseDraft(draft)
    if (Object.keys(clientErrors).length > 0) {
      const mapped: Record<string, string> = {}
      for (const [field, code] of Object.entries(clientErrors)) {
        if (code !== undefined) {
          mapped[field] = t(DRAFT_ERROR_KEYS[code])
        }
      }
      throw new ApiError(400, 'validation_failed', t('form.checkMarkedFields'), mapped)
    }

    const body = buildUpdateCourseRequest(draft, course)
    if (Object.keys(body).length > 0) {
      await update.mutateAsync(body)
    }
    if (draft.imageFile !== null) {
      await uploadImage.mutateAsync(draft.imageFile)
    } else if (draft.deleteImage && course.image_url !== undefined && course.image_url !== '') {
      await deleteImage.mutateAsync()
    }
    return courseRoute(course.id)
  }

  return (
    <FormPage
      title={t('course.dialog.settingsTitle')}
      description={t('course.settings.desc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={courseRoute(course.id)}
      width="wide"
      isDirty={isCourseDraftDirty(draft, initial)}
      submitLabel={t('course.form.saveAndDisplay')}
      errorByStatus={{
        403: t('course.dialog.settingsForbidden'),
        409: t('course.dialog.settingsConflict'),
      }}
      errorByCode={{
        course_code_taken: t('course.dialog.codeConflict'),
        id_number_taken: t('course.form.idNumberConflict'),
      }}
      afterCard={<CourseTransferSection course={course} creatableCategories={creatable} />}
      onSubmit={submit}
    >
      {(errors) => (
        <CourseFormBody
          mode="edit"
          courseId={course.id}
          currentImageUrl={course.image_url}
          isOpenCourse={course.status === 'published' && course.visibility === 'public' && course.visible}
          hasEnrollmentKey={course.has_enrollment_key}
          draft={draft}
          categories={options}
          errors={errors}
          onChange={change}
        />
      )}
    </FormPage>
  )
}

export function CourseSettingsPage() {
  const { t } = useI18n()
  const { courseId = '' } = useParams()
  const access = useManagedCourse(courseId)
  const categoriesQuery = useCategoriesQuery(useHasCapability('category:manage'), true)
  const categories = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )

  const title = t('course.dialog.settingsTitle')
  const fallbackPath = courseRoute(courseId)

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        {...access.unavailable}
      />
    )
  }

  const { course } = access
  const breadcrumbs: readonly FormPageCrumb[] = [courseCrumb(course), { label: title }]

  if (categoriesQuery.data === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={fallbackPath}
        error={categoriesQuery.isError ? categoriesQuery.error : undefined}
        onRetry={() => void categoriesQuery.refetch()}
        loadingLabel={t('course.field.categoryLoading')}
      />
    )
  }

  // Keyed so that the form never carries over between courses.
  return (
    <CourseSettingsForm
      key={course.id}
      course={course}
      categories={categories}
      breadcrumbs={breadcrumbs}
    />
  )
}
