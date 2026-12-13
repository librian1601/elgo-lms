import { useMemo, useRef, useState } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { CourseFormBody } from '../components/CourseFields.tsx'
import { FormPage } from '../components/FormPage.tsx'
import { FormPageUnavailable } from '../components/FormPageUnavailable.tsx'
import { useCanCreateCourse, useCreatableCategories } from '../hooks/useCoursePermissions.ts'
import {
  useCategoriesQuery,
  useCreateCourseMutation,
  useUploadCourseImageMutation,
} from '../hooks/useCourseQueries.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import {
  buildCreateCourseRequest,
  createInitialCourseDraft,
  isCourseDraftDirty,
  pickDefaultCategoryId,
  validateCourseDraft,
} from '../utils/courseDraft.ts'
import type { CourseDraftErrorKey, CourseFormDraft } from '../utils/courseDraft.ts'
import { courseRoute } from '../utils/routes.ts'

const FALLBACK_PATH = '/my-courses'

const DRAFT_ERROR_KEYS: Readonly<Record<CourseDraftErrorKey, TranslationKey>> = {
  title_required: 'course.form.errTitleRequired',
  short_name_required: 'course.form.errShortNameRequired',
  code_required: 'course.form.errCodeRequired',
  category_required: 'course.form.errCategoryRequired',
  end_date_required: 'course.form.errEndDateRequired',
  end_date_before_start: 'course.form.errEndDateBeforeStart',
  max_students_invalid: 'course.form.errMaxStudentsInvalid',
}

interface CourseCreateFormProps {
  readonly categories: readonly CategoryNode[]
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function CourseCreateForm({ categories, breadcrumbs }: CourseCreateFormProps) {
  const { t } = useI18n()
  const createCourse = useCreateCourseMutation()
  const uploadImage = useUploadCourseImageMutation()

  const [initial] = useState<CourseFormDraft>(() =>
    createInitialCourseDraft(pickDefaultCategoryId(categories)),
  )
  const [draft, setDraft] = useState<CourseFormDraft>(initial)
  // Remembers a newly created course ID if image upload fails, preventing duplicate creates on retry.
  const createdIdRef = useRef<string | null>(null)

  const change = (patch: Partial<CourseFormDraft>) =>
    setDraft((current) => ({ ...current, ...patch }))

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

    let courseId = createdIdRef.current
    if (courseId === null) {
      const created = await createCourse.mutateAsync(buildCreateCourseRequest(draft))
      courseId = created.id
      createdIdRef.current = courseId
    }
    if (draft.imageFile !== null) {
      await uploadImage.mutateAsync({ courseId, file: draft.imageFile })
    }
    return courseRoute(courseId)
  }

  return (
    <FormPage
      title={t('course.dialog.createTitle')}
      description={t('course.dialog.createDesc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={FALLBACK_PATH}
      width="wide"
      isDirty={isCourseDraftDirty(draft, initial)}
      submitLabel={t('course.form.saveAndDisplay')}
      pendingLabel={t('course.dialog.creating')}
      errorByStatus={{
        403: t('course.dialog.createForbidden'),
        409: t('course.dialog.codeConflict'),
      }}
      errorByCode={{
        course_code_taken: t('course.dialog.codeConflict'),
        id_number_taken: t('course.form.idNumberConflict'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <CourseFormBody
          mode="create"
          draft={draft}
          categories={categories}
          errors={errors}
          onChange={change}
        />
      )}
    </FormPage>
  )
}

export function CourseCreatePage() {
  const { t } = useI18n()
  const canCreate = useCanCreateCourse()
  const canManageCategories = useHasCapability('category:manage')
  const categoriesQuery = useCategoriesQuery(canManageCategories, true)
  const nodes = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )
  const categories = useCreatableCategories(nodes)

  const title = t('course.dialog.createTitle')
  const breadcrumbs: readonly FormPageCrumb[] = [
    { label: t('nav.myCourses'), to: '/my-courses' },
    { label: title },
  ]
  const shell = { title, breadcrumbs, fallbackPath: FALLBACK_PATH }

  if (!canCreate) {
    return (
      <FormPageUnavailable
        {...shell}
        message={{ title: t('formPage.forbiddenTitle'), body: t('course.create.forbiddenBody') }}
      />
    )
  }
  if (categoriesQuery.data === undefined) {
    return (
      <FormPageUnavailable
        {...shell}
        error={categoriesQuery.isError ? categoriesQuery.error : undefined}
        onRetry={() => void categoriesQuery.refetch()}
        loadingLabel={t('course.field.categoryLoading')}
      />
    )
  }
  if (categories.length === 0) {
    return (
      <FormPageUnavailable
        {...shell}
        message={{
          title,
          body: (
            <>
              {t('course.dialog.noCategoriesPrefix')}{' '}
              {canManageCategories ? (
                <Link to="/admin/categories" className="font-medium text-primary underline">
                  {t('course.dialog.createCategoryLink')}
                </Link>
              ) : (
                t('course.dialog.noCategoriesHint')
              )}
            </>
          ),
        }}
      />
    )
  }
  return <CourseCreateForm categories={categories} breadcrumbs={breadcrumbs} />
}
