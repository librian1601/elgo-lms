import { lazy, Suspense, useState } from 'react'
import { Navigate, useLocation, useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb, courseRoute } from '../../courses/utils/routes.ts'
import { ActivityFields } from '../components/ActivityFields.tsx'
import { useChoiceQuery } from '../choice/useChoiceQueries.ts'
import { useForumQuery } from '../forum/useForumQueries.ts'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import {
  useActivityMutations,
  useActivityQuery,
  useAssignmentQuery,
} from '../hooks/useActivityQueries.ts'
import type { Activity, FolderFile } from '../types.ts'
import {
  draftFromActivity,
  draftFromAssignment,
  draftFromChoice,
  draftFromForum,
  toActivityChange,
} from '../utils/draft.ts'
import type { ActivityDraft } from '../utils/draft.ts'
import { editQuizRoute } from '../../quizzes/utils/routes.ts'
import { activityRoute, editActivityRoute } from '../utils/format.ts'

const LazyFolderView = lazy(async () => {
  const module = await import('../components/FolderView.tsx')
  return { default: module.FolderView }
})

interface ActivityEditorProps {
  readonly activity: Activity
  readonly courseMaxUploadBytes: number
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function editTitleKey(activity: Pick<Activity, 'kind'>) {
  if (activity.kind === 'assignment') {
    return 'activity.edit.titleAssignment'
  }
  if (activity.kind === 'forum') {
    return 'activity.edit.titleForum'
  }
  if (activity.kind === 'choice') {
    return 'activity.edit.titleChoice'
  }
  if (activity.kind === 'attendance') {
    return 'activity.edit.titleAttendance'
  }
  return 'activity.edit.titleMaterial'
}

function ActivityEditForm({
  activity,
  courseMaxUploadBytes,
  initial,
  initialFolderFiles,
  breadcrumbs,
}: ActivityEditorProps & {
  readonly initial: ActivityDraft
  readonly initialFolderFiles?: readonly FolderFile[]
}) {
  const { t, locale } = useI18n()
  const { update } = useActivityMutations(activity.course_id)
  const [draft, setDraft] = useState(initial)

  const submit = async (): Promise<string> => {
    await update.mutateAsync(toActivityChange(activity.id, draft, initial, locale))
    if (activity.kind === 'text_media') {
      return courseRoute(activity.course_id)
    }
    return activityRoute(activity)
  }

  const afterCard =
    activity.kind === 'folder' ? (
      <Suspense
        fallback={
          <p aria-live="polite" className="text-sm text-text-muted">
            {t('activity.folder.loading')}
          </p>
        }
      >
        <LazyFolderView
          activityId={activity.id}
          activityTitle={draft.title || activity.title}
          initialFiles={initialFolderFiles}
          courseMaxUploadBytes={courseMaxUploadBytes}
          canManage
          effectiveEditMode
          heading={t('activity.folder.manageSectionTitle')}
          description={t('activity.folder.manageSectionDesc')}
        />
      </Suspense>
    ) : undefined

  return (
    <FormPage
      title={t(editTitleKey(activity))}
      description={t('activity.edit.desc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={
        activity.kind === 'text_media' ? courseRoute(activity.course_id) : activityRoute(activity)
      }
      width="wide"
      isDirty={hasChanges(draft, initial)}
      submitLabel={t('common.saveChanges')}
      errorByStatus={{ 403: t('activity.edit.forbidden') }}
      onSubmit={submit}
      afterCard={afterCard}
    >
      {(errors) => (
        <ActivityFields
          draft={draft}
          onChange={(changes) => setDraft((current) => ({ ...current, ...changes }))}
          errors={errors}
          editing
          courseId={activity.course_id}
          courseMaxUploadBytes={courseMaxUploadBytes}
        />
      )}
    </FormPage>
  )
}

/** Loads the current content first: a listing carries neither body nor settings. */
function ActivityEditor({ activity, courseMaxUploadBytes, breadcrumbs }: ActivityEditorProps) {
  const { t } = useI18n()
  const isAssignment = activity.kind === 'assignment'
  const isForum = activity.kind === 'forum'
  const isChoice = activity.kind === 'choice'
  const detail = useActivityQuery(activity.id)
  const assignment = useAssignmentQuery(activity.id, isAssignment)
  const forum = useForumQuery(activity.id, isForum)
  const choice = useChoiceQuery(activity.id, isChoice)
  const query = isAssignment ? assignment : isForum ? forum : isChoice ? choice : detail
  // Taken once, from a read made now, so that an old cached copy is never saved
  // back. Later refetches, failed ones included, leave the open form alone.
  const [initial, setInitial] = useState<ActivityDraft | null>(null)

  if (initial === null && query.isFetchedAfterMount && !query.isError) {
    if (isAssignment && assignment.data !== undefined) {
      setInitial(draftFromAssignment(assignment.data))
    } else if (isForum && forum.data !== undefined) {
      setInitial(draftFromForum(forum.data))
    } else if (isChoice && choice.data !== undefined) {
      setInitial(draftFromChoice(choice.data))
    } else if (!isAssignment && !isForum && !isChoice && detail.data !== undefined) {
      setInitial(draftFromActivity(detail.data))
    }
  }

  if (initial !== null) {
    return (
      <ActivityEditForm
        activity={activity}
        courseMaxUploadBytes={courseMaxUploadBytes}
        initial={initial}
        initialFolderFiles={detail.data?.folder_files}
        breadcrumbs={breadcrumbs}
      />
    )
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

  const breadcrumbs: readonly FormPageCrumb[] =
    activity.kind === 'text_media'
      ? [courseCrumb(access.course), { label: pageTitle }]
      : [
          courseCrumb(access.course),
          { label: activity.title, to: activityRoute(activity) },
          { label: pageTitle },
        ]

  // Keyed so that the form never carries over between activities.
  return (
    <ActivityEditor
      key={activity.id}
      activity={activity}
      courseMaxUploadBytes={access.course.max_upload_bytes}
      breadcrumbs={breadcrumbs}
    />
  )
}
