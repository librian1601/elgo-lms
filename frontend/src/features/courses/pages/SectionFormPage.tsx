import { useState } from 'react'
import { useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../components/FormPage.tsx'
import { FormPageUnavailable } from '../components/FormPageUnavailable.tsx'
import { useManagedCourse } from '../hooks/useCourseFormAccess.ts'
import { useSectionMutations } from '../hooks/useCourseQueries.ts'
import type { Section } from '../types.ts'
import { hasChanges } from '../utils/changes.ts'
import { courseCrumb, courseRoute } from '../utils/routes.ts'

interface SectionFormProps {
  readonly courseId: string
  /** Null appends a new section. */
  readonly section: Section | null
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function SectionForm({ courseId, section, breadcrumbs }: SectionFormProps) {
  const { t } = useI18n()
  const { create, update } = useSectionMutations(courseId)
  const [initial] = useState(() => ({
    title: section?.title ?? '',
    summary: section?.summary ?? '',
    isVisible: section?.is_visible ?? true,
  }))
  const [values, setValues] = useState(initial)
  const isNew = section === null

  const submit = async (): Promise<string> => {
    const body = { title: values.title, summary: values.summary, is_visible: values.isVisible }
    if (section === null) {
      await create.mutateAsync(body)
    } else {
      await update.mutateAsync({ sectionId: section.id, body })
    }
    return courseRoute(courseId)
  }

  return (
    <FormPage
      title={isNew ? t('course.sectionDialog.createTitle') : t('course.sectionDialog.editTitle')}
      description={isNew ? t('course.sectionForm.createDesc') : t('course.sectionForm.editDesc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={courseRoute(courseId)}
      isDirty={hasChanges(values, initial)}
      submitLabel={isNew ? t('course.sectionDialog.createSubmit') : t('common.saveChanges')}
      errorByStatus={{ 403: t('course.sectionDialog.forbidden') }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <Input
            label={t('course.sectionDialog.titleLabel')}
            name="title"
            value={values.title}
            onChange={(event) => setValues((current) => ({ ...current, title: event.target.value }))}
            placeholder={t('course.sectionDialog.titlePlaceholder')}
            error={errors['title']}
            maxLength={200}
            autoComplete="off"
            required
          />
          <Textarea
            label={t('course.sectionDialog.summaryLabel')}
            name="summary"
            rows={8}
            value={values.summary}
            onChange={(event) =>
              setValues((current) => ({ ...current, summary: event.target.value }))
            }
            error={errors['summary']}
            maxLength={10000}
          />
          <Checkbox
            label={t('course.sectionDialog.visibleLabel')}
            checked={values.isVisible}
            onChange={(event) =>
              setValues((current) => ({ ...current, isVisible: event.target.checked }))
            }
          />
        </>
      )}
    </FormPage>
  )
}

/** Adds a section at /sections/new, or edits one at /sections/:sectionId/edit. */
export function SectionFormPage() {
  const { t } = useI18n()
  const { courseId = '', sectionId } = useParams()
  const access = useManagedCourse(courseId)
  const isNew = sectionId === undefined
  const title = isNew ? t('course.sectionDialog.createTitle') : t('course.sectionDialog.editTitle')
  const fallbackPath = courseRoute(courseId)

  // Held once found: should a refetch no longer list it, the open form stays.
  const listed = access.course?.sections.find((candidate) => candidate.id === sectionId)
  const [held, setHeld] = useState(listed)
  if (listed !== undefined && held?.id !== listed.id) {
    setHeld(listed)
  }
  const found = held?.id === sectionId ? held : undefined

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
  const section = isNew ? null : found

  if (section === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={fallbackPath}
        message={{
          title: t('course.sectionForm.notFoundTitle'),
          body: t('course.sectionForm.notFoundBody'),
        }}
      />
    )
  }

  // Keyed so that the form never carries over between sections.
  return (
    <SectionForm
      key={`${course.id}:${section?.id ?? 'new'}`}
      courseId={course.id}
      section={section}
      breadcrumbs={breadcrumbs}
    />
  )
}
