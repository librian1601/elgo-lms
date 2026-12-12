import { useMemo, useState } from 'react'
import { useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { CourseFields } from '../components/CourseFields.tsx'
import type { CourseFieldValues } from '../components/CourseFields.tsx'
import { FormPage } from '../components/FormPage.tsx'
import { FormPageUnavailable } from '../components/FormPageUnavailable.tsx'
import { FormSection } from '../components/FormSection.tsx'
import { useManagedCourse } from '../hooks/useCourseFormAccess.ts'
import { useCreatableCategories } from '../hooks/useCoursePermissions.ts'
import { useCategoriesQuery, useCourseMutations } from '../hooks/useCourseQueries.ts'
import type { Course, UpdateCourseRequest } from '../types.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import { hasChanges } from '../utils/changes.ts'
import { parseSeatLimit } from '../utils/parseSeatLimit.ts'
import { courseCrumb, courseRoute } from '../utils/routes.ts'

interface CourseSettingsFormProps {
  readonly course: Course
  readonly categories: readonly CategoryNode[]
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function CourseSettingsForm({ course: current, categories, breadcrumbs }: CourseSettingsFormProps) {
  const { t, locale } = useI18n()
  // The course as the form opened it. Saving sends only what differs from it,
  // so a refetch meanwhile neither resets the form nor reverts others' edits.
  const [course] = useState(current)
  const { update } = useCourseMutations(course.id)
  const creatable = useCreatableCategories(categories)
  // Moving needs course:create at the destination; staying is always offered.
  const options = categories.filter(
    (node) => node.category.id === course.category_id || creatable.includes(node),
  )

  const [initialValues] = useState<CourseFieldValues>(() => ({
    categoryId: course.category_id,
    code: course.code,
    title: course.title,
    shortName: course.short_name,
    summary: course.summary,
    visibility: course.visibility,
    maxStudents: course.max_students === undefined ? '' : String(course.max_students),
  }))
  const [values, setValues] = useState(initialValues)
  const [selfEnrol, setSelfEnrol] = useState(course.self_enrol_enabled)
  const [newKey, setNewKey] = useState('')
  const [removeKey, setRemoveKey] = useState(false)
  const isDirty =
    hasChanges(values, initialValues) ||
    selfEnrol !== course.self_enrol_enabled ||
    newKey !== '' ||
    removeKey

  const submit = async (): Promise<string> => {
    const maxStudents = parseSeatLimit(values.maxStudents, locale)
    const body: UpdateCourseRequest = {
      ...(values.categoryId !== course.category_id ? { category_id: values.categoryId } : {}),
      ...(values.code !== course.code ? { code: values.code } : {}),
      ...(values.title !== course.title ? { title: values.title } : {}),
      ...(values.shortName !== course.short_name ? { short_name: values.shortName } : {}),
      ...(values.summary !== course.summary ? { summary: values.summary } : {}),
      ...(values.visibility !== course.visibility ? { visibility: values.visibility } : {}),
      ...(selfEnrol !== course.self_enrol_enabled ? { self_enrol_enabled: selfEnrol } : {}),
      ...(maxStudents !== (course.max_students ?? null) ? { max_students: maxStudents } : {}),
      ...(removeKey
        ? { enrollment_key: null }
        : newKey.trim() !== ''
          ? { enrollment_key: newKey }
          : {}),
    }
    if (Object.keys(body).length > 0) {
      await update.mutateAsync(body)
    }
    return courseRoute(course.id)
  }

  return (
    <FormPage
      title={t('course.dialog.settingsTitle')}
      description={t('course.settings.desc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={courseRoute(course.id)}
      isDirty={isDirty}
      submitLabel={t('common.saveChanges')}
      errorByStatus={{
        403: t('course.dialog.settingsForbidden'),
        409: t('course.dialog.settingsConflict'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <FormSection title={t('course.form.identityHeading')}>
            <CourseFields
              values={values}
              categories={options}
              errors={errors}
              onChange={(changes) => setValues((previous) => ({ ...previous, ...changes }))}
            />
          </FormSection>
          <FormSection title={t('course.form.enrolHeading')} divided>
            <Checkbox
              label={t('course.field.selfEnrol')}
              hint={t('course.field.selfEnrolHint')}
              checked={selfEnrol}
              onChange={(event) => setSelfEnrol(event.target.checked)}
            />
            <Input
              label={
                course.has_enrollment_key
                  ? t('course.field.enrolKeyEdit')
                  : t('course.field.enrolKey')
              }
              name="enrollment_key"
              value={newKey}
              onChange={(event) => setNewKey(event.target.value)}
              placeholder={t('course.field.enrolKeyPlaceholder')}
              hint={
                course.has_enrollment_key
                  ? t('course.field.enrolKeyHintHasKey')
                  : t('course.field.enrolKeyHintNew')
              }
              error={errors['enrollment_key']}
              disabled={removeKey}
              maxLength={128}
              autoComplete="off"
              spellCheck={false}
            />
            {course.has_enrollment_key && (
              <Checkbox
                label={t('course.field.clearEnrolKey')}
                checked={removeKey}
                onChange={(event) => setRemoveKey(event.target.checked)}
              />
            )}
          </FormSection>
        </>
      )}
    </FormPage>
  )
}

export function CourseSettingsPage() {
  const { t } = useI18n()
  const { courseId = '' } = useParams()
  const access = useManagedCourse(courseId)
  const categoriesQuery = useCategoriesQuery(useHasCapability('category:manage'))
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
