import { useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Lock, Pencil } from 'lucide-react'
import { Suspense, useEffect, useMemo, useRef, useState } from 'react'
import { Link, Navigate, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, buttonClassName } from '../../../components/ui/index.ts'
import { useEditMode, useRegisterCourseEditContext } from '../../../core/editmode/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import {
  useCompletionMutations,
  useCourseCompletionQuery,
} from '../../completion/hooks/useCompletionQueries.ts'
import { parsePrerequisiteBlock } from '../../completion/utils/completionLogic.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useCourseIndexSidebar } from '../../courses/hooks/useCourseIndexSidebar.tsx'
import { useCanEditCourse } from '../../courses/hooks/useCoursePermissions.ts'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { quizKeys } from '../../quizzes/hooks/useQuizQueries.ts'
import { ActivityRegistryView } from '../chooser/ActivityRegistryView.tsx'
import { ActivityHeaderCard } from '../components/ActivityHeaderCard.tsx'
import type { ActivityHeaderSlots } from '../components/ActivityHeaderCard.tsx'
import { DeleteActivityDialog } from '../components/DeleteActivityDialog.tsx'
import { databaseKeys } from '../database/useDatabaseQueries.ts'
import { imscpKeys } from '../imscp/useImscpQueries.ts'
import { feedbackKeys } from '../feedback/useFeedbackQueries.ts'
import { forumKeys } from '../forum/useForumQueries.ts'
import { glossaryKeys } from '../glossary/useGlossaryQueries.ts'
import { h5pKeys } from '../h5p/useH5pQueries.ts'
import { lessonKeys } from '../lesson/useLessonQueries.ts'
import { scormKeys } from '../scorm/useScormQueries.ts'
import { stickyNotesKeys } from '../stickynotes/useStickyNotesQueries.ts'
import { wikiKeys } from '../wiki/useWikiQueries.ts'
import { workshopKeys } from '../workshop/useWorkshopQueries.ts'
import { useCanManageActivities } from '../hooks/useActivityPermissions.ts'
import { activityKeys, useActivityQuery } from '../hooks/useActivityQueries.ts'
import type { ActivityDetail } from '../types.ts'
import { activityRoute, editActivityRoute } from '../utils/format.ts'

function BackToCourse({ courseId, title }: { readonly courseId: string; readonly title?: string }) {
  const { t } = useI18n()
  return (
    <Link
      to={`/courses/${encodeURIComponent(courseId)}`}
      className={buttonClassName('ghost', 'sm', '-ms-2.5 max-w-full')}
    >
      <ArrowLeft className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
      <span className="truncate">
        {title ?? t('activity.backToCourse')}
      </span>
    </Link>
  )
}

function ActivityView({ activity }: { readonly activity: ActivityDetail }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const client = useQueryClient()
  const course = useCourseQuery(activity.course_id)
  const categoryId = course.data?.category_id
  const canEditCourse = useCanEditCourse(
    activity.course_id,
    categoryId !== undefined ? [categoryId] : [],
  )
  const canManage = useCanManageActivities(activity.course_id, categoryId)
  const courseEditContext = useMemo(
    () =>
      course.data !== undefined
        ? {
            courseId: course.data.id,
            createdBy: course.data.created_by,
            hasEditCapability: canManage || canEditCourse,
          }
        : null,
    [canEditCourse, canManage, course.data],
  )
  useRegisterCourseEditContext(courseEditContext)
  const { effectiveEditMode } = useEditMode()
  const returnTo = useReturnToState()
  const [deleting, setDeleting] = useState(false)
  const completionEnabled = course.data?.completion_enabled === true
  const completionQuery = useCourseCompletionQuery(activity.course_id, completionEnabled)
  const { recordView, setManual } = useCompletionMutations(activity.course_id)
  const recordedViewRef = useRef<string | null>(null)

  const currentCompletion = useMemo(
    () => completionQuery.data?.activities.find((item) => item.activity_id === activity.id),
    [activity.id, completionQuery.data],
  )

  useEffect(() => {
    if (!completionEnabled || recordedViewRef.current === activity.id) {
      return
    }
    recordedViewRef.current = activity.id
    recordView.mutate(activity.id)
  }, [activity.id, completionEnabled, recordView])

  // Keep Course Index sidebar live & highlighting the active activity!
  useCourseIndexSidebar({ course: course.data, activeActivityId: activity.id })

  const leave = async () => {
    await navigate(`/courses/${encodeURIComponent(activity.course_id)}`, { replace: true })
    client.removeQueries({ queryKey: activityKeys.detail(activity.id) })
    client.removeQueries({ queryKey: activityKeys.assignment(activity.id) })
    client.removeQueries({ queryKey: activityKeys.folderFiles(activity.id) })
    client.removeQueries({ queryKey: activityKeys.bookChapters(activity.id) })
    client.removeQueries({ queryKey: forumKeys.forum(activity.id) })
    client.removeQueries({ queryKey: feedbackKeys.activity(activity.id) })
    client.removeQueries({ queryKey: glossaryKeys.activity(activity.id) })
    client.removeQueries({ queryKey: stickyNotesKeys.activity(activity.id) })
    client.removeQueries({ queryKey: wikiKeys.activity(activity.id) })
    client.removeQueries({ queryKey: lessonKeys.activity(activity.id) })
    client.removeQueries({ queryKey: workshopKeys.activity(activity.id) })
    client.removeQueries({ queryKey: databaseKeys.activity(activity.id) })
    client.removeQueries({ queryKey: imscpKeys.activity(activity.id) })
    client.removeQueries({ queryKey: scormKeys.activity(activity.id) })
    client.removeQueries({ queryKey: h5pKeys.activity(activity.id) })
    client.removeQueries({ queryKey: quizKeys.detail(activity.id) })
  }

  const isQuiz = activity.kind === 'quiz'
  const needsCourseContext = activity.kind === 'assignment' || isQuiz
  const bodyLoadingLabel = isQuiz
    ? t('quiz.view.loading')
    : activity.kind === 'assignment'
      ? t('assignment.loading')
      : activity.kind === 'folder'
        ? t('activity.folder.loading')
        : activity.kind === 'book'
          ? t('activity.book.loading')
          : activity.kind === 'forum'
            ? t('activity.forum.loading')
            : activity.kind === 'feedback'
              ? t('activity.feedback.loading')
              : activity.kind === 'glossary'
                ? t('activity.glossary.loading')
                : activity.kind === 'sticky_notes'
                  ? t('activity.stickyNotes.loading')
                  : activity.kind === 'wiki'
                    ? t('activity.wiki.loading')
                    : activity.kind === 'lesson'
                      ? t('activity.lesson.loading')
                      : activity.kind === 'workshop'
                        ? t('activity.workshop.loading')
                        : activity.kind === 'database'
                          ? t('activity.database.loading')
                          : activity.kind === 'imscp'
                            ? t('activity.imscp.loading')
                            : activity.kind === 'scorm'
                              ? t('activity.scorm.loading')
                              : activity.kind === 'h5p'
                                ? t('activity.h5p.loading')
                                : t('activity.loadingDetail')

  // Quiz settings and deletion live inside the Quiz Settings tab, so the
  // header omits the Edit/Delete bar and edit-mode banner for quizzes only.
  const editControls =
    !isQuiz && canManage && effectiveEditMode ? (
      <div className="space-y-3 border-t border-border pt-4">
        <div
          role="status"
          className="flex items-center gap-2 rounded-sm border border-border bg-accent-soft px-3 py-2 text-xs font-medium text-accent-foreground"
        >
          <Pencil className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <span>{t('editMode.activityBanner')}</span>
        </div>
        <div className="flex flex-wrap gap-2">
          <Link
            to={editActivityRoute(activity)}
            state={returnTo}
            className={buttonClassName('secondary', 'sm')}
          >
            {t('common.edit')}
          </Link>
          <Button variant="ghost-danger" size="sm" onClick={() => setDeleting(true)}>
            {t('common.delete')}
          </Button>
        </div>
      </div>
    ) : undefined

  const renderHeader = (slots?: ActivityHeaderSlots) => (
    <ActivityHeaderCard
      activity={activity}
      completionEnabled={completionEnabled}
      currentCompletion={currentCompletion}
      manualPending={setManual.isPending}
      onToggleManualCompletion={() => {
        if (currentCompletion === undefined) {
          return
        }
        setManual.mutate({
          activityId: activity.id,
          status: currentCompletion.status === 'completed' ? 'incomplete' : 'completed',
        })
      }}
      editControls={editControls}
      slots={slots}
    />
  )

  return (
    <div className="space-y-6">
      <BackToCourse courseId={activity.course_id} title={course.data?.title} />

      {!isQuiz && renderHeader()}

      {needsCourseContext && course.isPending ? (
        // Who may grade depends on the course, so wait rather than flash a form.
        <>
          {isQuiz && renderHeader()}
          <p aria-live="polite" className="text-sm text-text-muted">
            {bodyLoadingLabel}
          </p>
        </>
      ) : (
        <Suspense
          fallback={
            <>
              {isQuiz && renderHeader()}
              <p aria-live="polite" className="text-sm text-text-muted">
                {bodyLoadingLabel}
              </p>
            </>
          }
        >
          <ActivityRegistryView
            activity={activity}
            categoryId={categoryId}
            courseMaxUploadBytes={course.data?.max_upload_bytes}
            canManage={canManage}
            effectiveEditMode={effectiveEditMode}
            renderHeader={isQuiz ? renderHeader : undefined}
          />
        </Suspense>
      )}

      <ExtensionSlot
        name="activity.panel"
        context={{ courseId: activity.course_id, activityId: activity.id, kind: activity.kind }}
      />

      {!isQuiz && deleting && (
        <DeleteActivityDialog
          activity={activity}
          onDeleted={leave}
          onClose={() => setDeleting(false)}
        />
      )}
    </div>
  )
}

export function ActivityDetailPage() {
  const { t, locale } = useI18n()
  const { courseId = '', activityId = '' } = useParams()
  const query = useActivityQuery(activityId)
  const activity = query.data

  if (activity !== undefined) {
    if (activity.course_id !== courseId) {
      return <Navigate to={activityRoute(activity)} replace />
    }
    // Keyed so that dialogs and form state never carry over between activities.
    return <ActivityView key={activity.id} activity={activity} />
  }

  if (!query.isError) {
    return (
      <p aria-live="polite" className="text-sm text-text-muted">
        {t('common.loadingActivity')}
      </p>
    )
  }

  const status = query.error instanceof ApiError ? query.error.status : 0
  const prereqBlock = parsePrerequisiteBlock(query.error)
  return (
    <div className="space-y-5">
      <BackToCourse courseId={courseId} />
      {prereqBlock !== null ? (
        <section className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8">
          <div className="flex items-start gap-3">
            <span
              aria-hidden="true"
              className="mt-0.5 inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-sm bg-warning-soft text-warning-foreground"
            >
              <Lock className="h-4 w-4" />
            </span>
            <div className="space-y-1">
              <h1 className="font-display text-2xl font-medium text-foreground">
                {t('completion.lockedPageTitle')}
              </h1>
              <p className="max-w-prose text-sm text-text-muted">
                {t('completion.lockedPageBody')}
              </p>
            </div>
          </div>

          {prereqBlock.ids.length > 0 && (
            <div className="space-y-2 border-t border-border pt-4">
              <h2 className="text-xs font-semibold tracking-wide text-text-muted uppercase">
                {t('completion.lockedPageListLabel')}
              </h2>
              <ul className="divide-y divide-border rounded-sm border border-border">
                {prereqBlock.ids.map((id, idx) => (
                  <li
                    key={id}
                    className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
                  >
                    <span className="text-sm font-medium text-foreground">
                      {prereqBlock.titles[idx] ?? id}
                    </span>
                    <Link
                      to={activityRoute({ course_id: courseId, id })}
                      className={buttonClassName('secondary', 'sm')}
                    >
                      {t('completion.lockedOpenPrereq')}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </section>
      ) : status === 403 || status === 404 ? (
        <div className="space-y-2 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8">
          <h1 className="font-display text-2xl font-medium text-foreground">
            {status === 403 ? t('activity.forbiddenTitle') : t('activity.notFoundTitle')}
          </h1>
          <p className="max-w-prose text-sm text-text-muted">
            {status === 403 ? t('activity.forbiddenBody') : t('activity.notFoundHiddenBody')}
          </p>
        </div>
      ) : (
        <ErrorNotice
          message={toFormError(query.error, {}, {}, locale).message}
          onRetry={() => void query.refetch()}
        />
      )}
    </div>
  )
}
