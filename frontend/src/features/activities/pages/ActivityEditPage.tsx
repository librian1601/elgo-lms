import { lazy, Suspense, useState } from 'react'
import { Navigate, useLocation, useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { CompletionRuleFields } from '../../completion/components/CompletionRuleFields.tsx'
import {
  useCompletionMutations,
  useCourseCompletionQuery,
} from '../../completion/hooks/useCompletionQueries.ts'
import {
  EMPTY_COMPLETION_DRAFT,
  draftFromCompletionItem,
  hasCompletionDraftChanges,
  toCompletionRuleRequest,
  validateCompletionDraft,
} from '../../completion/utils/completionLogic.ts'
import type { CompletionFormDraft } from '../../completion/utils/completionLogic.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb, courseRoute } from '../../courses/utils/routes.ts'
import { ActivityFields } from '../components/ActivityFields.tsx'
import { explainPackageError } from '../imscp/packageError.ts'
import { useChoiceQuery } from '../choice/useChoiceQueries.ts'
import { useDatabaseQuery } from '../database/useDatabaseQueries.ts'
import { useFeedbackQuery } from '../feedback/useFeedbackQueries.ts'
import { useForumQuery } from '../forum/useForumQueries.ts'
import { useGlossaryQuery } from '../glossary/useGlossaryQueries.ts'
import { useImscpQuery } from '../imscp/useImscpQueries.ts'
import { useLessonQuery } from '../lesson/useLessonQueries.ts'
import { useH5pQuery } from '../h5p/useH5pQueries.ts'
import { useScormQuery } from '../scorm/useScormQueries.ts'
import { useStickyNotesQuery } from '../stickynotes/useStickyNotesQueries.ts'
import { useWikiQuery } from '../wiki/useWikiQueries.ts'
import { useWorkshopQuery } from '../workshop/useWorkshopQueries.ts'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import {
  useActivityMutations,
  useActivityQuery,
  useAssignmentQuery,
  useCourseActivitiesQuery,
} from '../hooks/useActivityQueries.ts'
import type { Activity, FolderFile } from '../types.ts'
import {
  draftFromActivity,
  draftFromAssignment,
  draftFromChoice,
  draftFromDatabase,
  draftFromFeedback,
  draftFromForum,
  draftFromGlossary,
  draftFromImscp,
  draftFromLesson,
  draftFromH5p,
  draftFromScorm,
  draftFromStickyNotes,
  draftFromWiki,
  draftFromWorkshop,
  toActivityChange,
} from '../utils/draft.ts'
import type { ActivityDraft } from '../utils/draft.ts'
import { editQuizRoute } from '../../quizzes/utils/routes.ts'
import { activityRoute, editActivityRoute, invalidField } from '../utils/format.ts'

const LazyFolderView = lazy(async () => {
  const module = await import('../components/FolderView.tsx')
  return { default: module.FolderView }
})

interface ActivityEditorProps {
  readonly activity: Activity
  readonly courseMaxUploadBytes: number
  readonly completionEnabled: boolean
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
  if (activity.kind === 'feedback') {
    return 'activity.edit.titleFeedback'
  }
  if (activity.kind === 'glossary') {
    return 'activity.edit.titleGlossary'
  }
  if (activity.kind === 'sticky_notes') {
    return 'activity.edit.titleStickyNotes'
  }
  if (activity.kind === 'wiki') {
    return 'activity.edit.titleWiki'
  }
  if (activity.kind === 'lesson') {
    return 'activity.edit.titleLesson'
  }
  if (activity.kind === 'workshop') {
    return 'activity.edit.titleWorkshop'
  }
  if (activity.kind === 'database') {
    return 'activity.edit.titleDatabase'
  }
  if (activity.kind === 'imscp') {
    return 'activity.edit.titleImscp'
  }
  if (activity.kind === 'scorm') {
    return 'activity.edit.titleScorm'
  }
  if (activity.kind === 'h5p') {
    return 'activity.edit.titleH5p'
  }
  return 'activity.edit.titleMaterial'
}

function ActivityEditForm({
  activity,
  courseMaxUploadBytes,
  completionEnabled,
  initial,
  initialCompletion,
  initialFolderFiles,
  breadcrumbs,
}: ActivityEditorProps & {
  readonly initial: ActivityDraft
  readonly initialCompletion: CompletionFormDraft
  readonly initialFolderFiles?: readonly FolderFile[]
}) {
  const { t, locale } = useI18n()
  const { update } = useActivityMutations(activity.course_id)
  const { setRule, setPrerequisites } = useCompletionMutations(activity.course_id)
  const courseActivities = useCourseActivitiesQuery(activity.course_id).data?.items ?? []
  const [draft, setDraft] = useState(initial)
  const [completionDraft, setCompletionDraft] = useState<CompletionFormDraft>(initialCompletion)

  const submit = async (): Promise<string> => {
    if (completionEnabled) {
      const compErr = validateCompletionDraft(completionDraft)
      if (compErr === 'auto_condition_required') {
        throw invalidField('mode', t('completion.form.errAutoConditionRequired'))
      }
      if (compErr === 'min_grade_range') {
        throw invalidField('min_grade_percent', t('completion.form.errMinGradeRange'))
      }
    }

    if (hasChanges(draft, initial)) {
      try {
        await update.mutateAsync(
          toActivityChange(activity.id, draft, initial, locale, courseMaxUploadBytes),
        )
      } catch (err) {
        throw explainPackageError(err, t)
      }
    }

    if (completionEnabled && hasCompletionDraftChanges(completionDraft, initialCompletion)) {
      try {
        await setRule.mutateAsync({
          activityId: activity.id,
          request: toCompletionRuleRequest(completionDraft),
        })
        await setPrerequisites.mutateAsync({
          activityId: activity.id,
          prerequisiteActivityIds: completionDraft.prerequisiteIds,
        })
      } catch (err) {
        if (err instanceof ApiError && err.code === 'prerequisite_cycle') {
          throw invalidField('prerequisite_activity_ids', t('completion.form.errPrereqCycle'))
        }
        throw err
      }
    }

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
      isDirty={
        hasChanges(draft, initial) ||
        (completionEnabled && hasCompletionDraftChanges(completionDraft, initialCompletion))
      }
      submitLabel={t('common.saveChanges')}
      pendingLabel={
        (draft.type === 'imscp' || draft.type === 'scorm' || draft.type === 'h5p') &&
        draft.file !== null
          ? t('activity.create.uploading')
          : undefined
      }
      errorByStatus={{ 403: t('activity.edit.forbidden') }}
      errorByCode={{ feedback_anonymity_locked: t('activity.feedback.errAnonymityLocked') }}
      onSubmit={submit}
      afterCard={afterCard}
    >
      {(errors) => (
        <>
          <ActivityFields
            draft={draft}
            onChange={(changes) => setDraft((current) => ({ ...current, ...changes }))}
            errors={errors}
            editing
            courseId={activity.course_id}
            courseMaxUploadBytes={courseMaxUploadBytes}
          />
          {completionEnabled && (
            <CompletionRuleFields
              activityKind={activity.kind}
              currentActivityId={activity.id}
              courseActivities={courseActivities}
              value={completionDraft}
              onChange={(changes) =>
                setCompletionDraft((current) => ({ ...current, ...changes }))
              }
              errors={errors}
            />
          )}
        </>
      )}
    </FormPage>
  )
}

/** Loads the current content first: a listing carries neither body nor settings. */
function ActivityEditor({
  activity,
  courseMaxUploadBytes,
  completionEnabled,
  breadcrumbs,
}: ActivityEditorProps) {
  const { t } = useI18n()
  const isAssignment = activity.kind === 'assignment'
  const isForum = activity.kind === 'forum'
  const isChoice = activity.kind === 'choice'
  const isFeedback = activity.kind === 'feedback'
  const isGlossary = activity.kind === 'glossary'
  const isStickyNotes = activity.kind === 'sticky_notes'
  const isWiki = activity.kind === 'wiki'
  const isLesson = activity.kind === 'lesson'
  const isWorkshop = activity.kind === 'workshop'
  const isDatabase = activity.kind === 'database'
  const isImscp = activity.kind === 'imscp'
  const isScorm = activity.kind === 'scorm'
  const isH5p = activity.kind === 'h5p'
  const detail = useActivityQuery(activity.id)
  const assignment = useAssignmentQuery(activity.id, isAssignment)
  const forum = useForumQuery(activity.id, isForum)
  const choice = useChoiceQuery(activity.id, isChoice)
  const feedback = useFeedbackQuery(activity.id, isFeedback)
  const glossary = useGlossaryQuery(activity.id, isGlossary)
  const stickyNotes = useStickyNotesQuery(activity.id, isStickyNotes)
  const wiki = useWikiQuery(activity.id, isWiki)
  const lesson = useLessonQuery(activity.id, isLesson)
  const workshop = useWorkshopQuery(activity.id, isWorkshop)
  const database = useDatabaseQuery(activity.id, isDatabase)
  const imscp = useImscpQuery(activity.id, isImscp)
  const scorm = useScormQuery(activity.id, isScorm)
  const h5p = useH5pQuery(activity.id, isH5p)
  const completionQuery = useCourseCompletionQuery(activity.course_id, completionEnabled)
  const query = isAssignment
    ? assignment
    : isForum
      ? forum
      : isChoice
        ? choice
        : isFeedback
          ? feedback
          : isGlossary
            ? glossary
            : isStickyNotes
              ? stickyNotes
              : isWiki
                ? wiki
                : isLesson
                  ? lesson
                  : isWorkshop
                    ? workshop
                    : isDatabase
                      ? database
                      : isImscp
                        ? imscp
                        : isScorm
                          ? scorm
                          : isH5p
                            ? h5p
                            : detail
  // Taken once, from a read made now, so that an old cached copy is never saved
  // back. Later refetches, failed ones included, leave the open form alone.
  const [initial, setInitial] = useState<ActivityDraft | null>(null)
  const [initialCompletion, setInitialCompletion] = useState<CompletionFormDraft | null>(null)

  const completionReady = !completionEnabled || completionQuery.isFetchedAfterMount || completionQuery.isError

  if (initial === null && query.isFetchedAfterMount && !query.isError && completionReady) {
    let nextDraft: ActivityDraft | null = null
    if (isAssignment && assignment.data !== undefined) {
      nextDraft = draftFromAssignment(assignment.data)
    } else if (isForum && forum.data !== undefined) {
      nextDraft = draftFromForum(forum.data)
    } else if (isChoice && choice.data !== undefined) {
      nextDraft = draftFromChoice(choice.data)
    } else if (isFeedback && feedback.data !== undefined) {
      nextDraft = draftFromFeedback(feedback.data)
    } else if (isGlossary && glossary.data !== undefined) {
      nextDraft = draftFromGlossary(glossary.data)
    } else if (isStickyNotes && stickyNotes.data !== undefined) {
      nextDraft = draftFromStickyNotes(stickyNotes.data)
    } else if (isWiki && wiki.data !== undefined) {
      nextDraft = draftFromWiki(wiki.data)
    } else if (isLesson && lesson.data !== undefined) {
      nextDraft = draftFromLesson(lesson.data)
    } else if (isWorkshop && workshop.data !== undefined) {
      nextDraft = draftFromWorkshop(workshop.data)
    } else if (isDatabase && database.data !== undefined) {
      nextDraft = draftFromDatabase(database.data)
    } else if (isImscp && imscp.data !== undefined) {
      nextDraft = draftFromImscp(imscp.data)
    } else if (isScorm && scorm.data !== undefined) {
      nextDraft = draftFromScorm(scorm.data)
    } else if (isH5p && h5p.data !== undefined) {
      nextDraft = draftFromH5p(h5p.data)
    } else if (query === detail && detail.data !== undefined) {
      nextDraft = draftFromActivity(detail.data)
    }
    if (nextDraft !== null) {
      setInitial(nextDraft)
      const item = completionQuery.data?.activities.find((a) => a.activity_id === activity.id)
      setInitialCompletion(completionEnabled ? draftFromCompletionItem(item) : EMPTY_COMPLETION_DRAFT)
    }
  }

  if (initial !== null && initialCompletion !== null) {
    return (
      <ActivityEditForm
        activity={activity}
        courseMaxUploadBytes={courseMaxUploadBytes}
        completionEnabled={completionEnabled}
        initial={initial}
        initialCompletion={initialCompletion}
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
      completionEnabled={access.course.completion_enabled}
      breadcrumbs={breadcrumbs}
    />
  )
}
