import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { CourseFields } from '../components/CourseFields.tsx'
import type { CourseFieldValues } from '../components/CourseFields.tsx'
import { FormPage } from '../components/FormPage.tsx'
import { FormPageUnavailable } from '../components/FormPageUnavailable.tsx'
import { FormSection } from '../components/FormSection.tsx'
import { useCategoriesQuery, useCreateCourseMutation } from '../hooks/useCourseQueries.ts'
import { useCanCreateCourse, useCreatableCategories } from '../hooks/useCoursePermissions.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import { hasChanges } from '../utils/changes.ts'
import { parseSeatLimit } from '../utils/parseSeatLimit.ts'
import { courseRoute } from '../utils/routes.ts'

const FALLBACK_PATH = '/my-courses'

const EMPTY_VALUES: CourseFieldValues = {
  categoryId: '',
  code: '',
  title: '',
  shortName: '',
  summary: '',
  visibility: 'public',
  maxStudents: '',
}

interface CourseCreateFormProps {
  readonly categories: readonly CategoryNode[]
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function CourseCreateForm({ categories, breadcrumbs }: CourseCreateFormProps) {
  const { t, locale } = useI18n()
  const createCourse = useCreateCourseMutation()
  const [values, setValues] = useState(EMPTY_VALUES)
  const [selfEnrol, setSelfEnrol] = useState(false)
  const [enrollmentKey, setEnrollmentKey] = useState('')
  const isDirty = hasChanges(values, EMPTY_VALUES) || selfEnrol || enrollmentKey !== ''

  const submit = async (): Promise<string> => {
    const maxStudents = parseSeatLimit(values.maxStudents, locale)
    const course = await createCourse.mutateAsync({
      category_id: values.categoryId,
      code: values.code,
      title: values.title,
      short_name: values.shortName,
      summary: values.summary,
      visibility: values.visibility,
      self_enrol_enabled: selfEnrol,
      ...(selfEnrol && enrollmentKey.trim() !== '' ? { enrollment_key: enrollmentKey } : {}),
      ...(maxStudents !== null ? { max_students: maxStudents } : {}),
    })
    return courseRoute(course.id)
  }

  return (
    <FormPage
      title={t('course.dialog.createTitle')}
      description={t('course.dialog.createDesc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={FALLBACK_PATH}
      isDirty={isDirty}
      submitLabel={t('course.dialog.createSubmit')}
      pendingLabel={t('course.dialog.creating')}
      errorByStatus={{
        403: t('course.dialog.createForbidden'),
        409: t('course.dialog.codeConflict'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <FormSection title={t('course.form.identityHeading')}>
            <CourseFields
              values={values}
              categories={categories}
              errors={errors}
              onChange={(changes) => setValues((current) => ({ ...current, ...changes }))}
            />
          </FormSection>
          <FormSection title={t('course.form.enrolHeading')} divided>
            <Checkbox
              label={t('course.field.selfEnrol')}
              hint={t('course.field.selfEnrolHint')}
              checked={selfEnrol}
              onChange={(event) => setSelfEnrol(event.target.checked)}
            />
            {selfEnrol && (
              <Input
                label={t('course.field.enrolKey')}
                name="enrollment_key"
                value={enrollmentKey}
                onChange={(event) => setEnrollmentKey(event.target.value)}
                placeholder={t('course.field.enrolKeyPlaceholder')}
                error={errors['enrollment_key']}
                maxLength={128}
                autoComplete="off"
                spellCheck={false}
              />
            )}
          </FormSection>
        </>
      )}
    </FormPage>
  )
}

export function CourseCreatePage() {
  const { t } = useI18n()
  const canCreate = useCanCreateCourse()
  const canManageCategories = useHasCapability('category:manage')
  const categoriesQuery = useCategoriesQuery(canManageCategories)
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
