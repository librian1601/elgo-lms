import { useState } from 'react'
import { Navigate, useLocation, useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { ActivityFields } from '../components/ActivityFields.tsx'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import {
  useActivityMutations,
  useActivityQuery,
  useAssignmentQuery,
} from '../hooks/useActivityQueries.ts'
import type { Activity } from '../types.ts'
import { draftFromActivity, draftFromAssignment, toActivityChange } from '../utils/draft.ts'
import type { ActivityDraft } from '../utils/draft.ts'
import { editQuizRoute } from '../../quizzes/utils/routes.ts'
import { activityRoute, editActivityRoute } from '../utils/format.ts'

interface ActivityEditorProps {
  readonly activity: Activity
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function editTitleKey(activity: Pick<Activity, 'kind'>) {
  return activity.kind === 'assignment' ? 'activity.edit.titleAssignment' : 'activity.edit.titleMaterial'
}

function ActivityEditForm({
  activity,
  initial,
  breadcrumbs,
}: ActivityEditorProps & { readonly initial: ActivityDraft }) {
  const { t, locale } = useI18n()
  const { update } = useActivityMutations(activity.course_id)
  const [draft, setDraft] = useState(initial)

  const submit = async (): Promise<string> => {
    await update.mutateAsync(toActivityChange(activity.id, draft, initial, locale))
    return activityRoute(activity)
  }

  return (
    <FormPage
      title={t(editTitleKey(activity))}
      description={t('activity.edit.desc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      isDirty={hasChanges(draft, initial)}
      submitLabel={t('common.saveChanges')}
      errorByStatus={{ 403: t('activity.edit.forbidden') }}
      onSubmit={submit}
    >
      {(errors) => (
        <ActivityFields
          draft={draft}
          onChange={(changes) => setDraft((current) => ({ ...current, ...changes }))}
          errors={errors}
          editing
        />
      )}
    </FormPage>
  )
}

/** Loads the current content first: a listing carries neither body nor settings. */
function ActivityEditor({ activity, breadcrumbs }: ActivityEditorProps) {
  const { t } = useI18n()
  const isAssignment = activity.kind === 'assignment'
  const detail = useActivityQuery(activity.id)
  const assignment = useAssignmentQuery(activity.id, isAssignment)
  const query = isAssignment ? assignment : detail
  // Taken once, from a read made now, so that an old cached copy is never saved
  // back. Later refetches, failed ones included, leave the open form alone.
  const [initial, setInitial] = useState<ActivityDraft | null>(null)

  if (initial === null && query.isFetchedAfterMount && !query.isError) {
    if (isAssignment && assignment.data !== undefined) {
      setInitial(draftFromAssignment(assignment.data))
    } else if (!isAssignment && detail.data !== undefined) {
      setInitial(draftFromActivity(detail.data))
    }
  }

  if (initial !== null) {
    return <ActivityEditForm activity={activity} initial={initial} breadcrumbs={breadcrumbs} />
  }

  return (
    <FormPageUnavailable
      title={t(editTitleKey(activity))}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('activity.edit.loadingLatest')}
      notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
    />
  )
}

export function ActivityEditPage() {
  const { t } = useI18n()
  const { courseId = '', activityId = '' } = useParams()
  const { state } = useLocation()
  const activityQuery = useActivityQuery(activityId)
  const access = useActivityManagedCourse(courseId)
  const activity = activityQuery.data
  const title = t('activity.edit.titleMaterial')
  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })

  if (activity === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={activityQuery.isError ? activityQuery.error : undefined}
        onRetry={() => void activityQuery.refetch()}
        loadingLabel={t('common.loadingActivity')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }
  if (activity.course_id !== courseId) {
    return <Navigate to={editActivityRoute(activity)} replace />
  }
  if (activity.kind === 'quiz') {
    // A quiz has its own settings page; the history entry and its way back stay.
    return <Navigate to={editQuizRoute(activity.course_id, activity.id)} replace state={state} />
  }

  const pageTitle = t(editTitleKey(activity))
  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={pageTitle}
        breadcrumbs={[{ label: pageTitle }]}
        fallbackPath={fallbackPath}
        width="wide"
        {...access.unavailable}
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: activity.title, to: activityRoute(activity) },
    { label: pageTitle },
  ]

  // Keyed so that the form never carries over between activities.
  return <ActivityEditor key={activity.id} activity={activity} breadcrumbs={breadcrumbs} />
}
