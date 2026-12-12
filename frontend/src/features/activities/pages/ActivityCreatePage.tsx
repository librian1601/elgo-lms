import { useState } from 'react'
import { useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { RadioGroup } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import type { Section } from '../../courses/types.ts'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb, courseRoute } from '../../courses/utils/routes.ts'
import { ActivityFields } from '../components/ActivityFields.tsx'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import { useActivityMutations } from '../hooks/useActivityQueries.ts'
import { EMPTY_DRAFT, toNewActivity } from '../utils/draft.ts'
import type { ActivityDraft, DraftType } from '../utils/draft.ts'
import { activityRoute } from '../utils/format.ts'

interface ActivityCreateFormProps {
  readonly courseId: string
  readonly section: Section
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function ActivityCreateForm({ courseId, section, breadcrumbs }: ActivityCreateFormProps) {
  const { t, locale } = useI18n()
  const { create } = useActivityMutations(courseId)
  const [draft, setDraft] = useState<ActivityDraft>(EMPTY_DRAFT)
  const change = (changes: Partial<ActivityDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const typeOptions: readonly RadioOption<DraftType>[] = [
    {
      value: 'file',
      label: t('activity.create.optFileLabel'),
      hint: t('activity.create.optFileHint'),
    },
    {
      value: 'url',
      label: t('activity.create.optUrlLabel'),
      hint: t('activity.create.optUrlHint'),
    },
    {
      value: 'page',
      label: t('activity.create.optPageLabel'),
      hint: t('activity.create.optPageHint'),
    },
    {
      value: 'assignment',
      label: t('activity.create.optAssignmentLabel'),
      hint: t('activity.create.optAssignmentHint'),
    },
    {
      value: 'quiz',
      label: t('activity.create.optQuizLabel'),
      hint: t('activity.create.optQuizHint'),
    },
  ]

  const submitLabels: Readonly<Record<DraftType, string>> = {
    file: t('activity.create.submitFile'),
    url: t('activity.create.submitUrl'),
    page: t('activity.create.submitPage'),
    assignment: t('activity.create.submitAssignment'),
    quiz: t('activity.create.submitQuiz'),
  }

  const submit = async (): Promise<string> => {
    const id = await create.mutateAsync({
      sectionId: section.id,
      input: toNewActivity(draft, locale),
    })
    // Straight to the new activity: a quiz picks its questions there, and
    // everything else can be checked as participants will see it.
    return activityRoute({ course_id: courseId, id })
  }

  return (
    <FormPage
      title={t('activity.create.title')}
      description={t('activity.create.desc', { section: section.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={courseRoute(courseId)}
      width="wide"
      isDirty={hasChanges(draft, EMPTY_DRAFT)}
      submitLabel={submitLabels[draft.type]}
      pendingLabel={draft.type === 'file' ? t('activity.create.uploading') : t('common.saving')}
      errorByStatus={{ 403: t('activity.create.forbidden') }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <RadioGroup
            legend={t('activity.create.legend')}
            name="type"
            value={draft.type}
            options={typeOptions}
            // The picker is remounted per type, so a chosen file is forgotten too.
            onChange={(type) => change({ type, file: null })}
          />
          <div className="space-y-5 border-t border-border pt-6">
            <ActivityFields draft={draft} onChange={change} errors={errors} editing={false} />
          </div>
        </>
      )}
    </FormPage>
  )
}

export function ActivityCreatePage() {
  const { t } = useI18n()
  const { courseId = '', sectionId = '' } = useParams()
  const access = useActivityManagedCourse(courseId)
  const title = t('activity.create.title')
  const fallbackPath = courseRoute(courseId)

  // Held once found: should a refetch no longer list it, the open draft stays.
  const listed = access.course?.sections.find((candidate) => candidate.id === sectionId)
  const [held, setHeld] = useState(listed)
  if (listed !== undefined && held?.id !== listed.id) {
    setHeld(listed)
  }
  const section = held?.id === sectionId ? held : undefined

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

  const { course } = access
  const breadcrumbs: readonly FormPageCrumb[] = [courseCrumb(course), { label: title }]

  if (section === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={fallbackPath}
        width="wide"
        message={{
          title: t('course.sectionForm.notFoundTitle'),
          body: t('course.sectionForm.notFoundBody'),
        }}
      />
    )
  }

  // Keyed so that a draft never carries over between sections.
  return (
    <ActivityCreateForm
      key={`${course.id}:${section.id}`}
      courseId={course.id}
      section={section}
      breadcrumbs={breadcrumbs}
    />
  )
}
