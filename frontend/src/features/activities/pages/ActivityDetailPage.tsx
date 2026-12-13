import { useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Pencil } from 'lucide-react'
import { Suspense, useMemo, useState } from 'react'
import { Link, Navigate, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, StatusIndicator, buttonClassName } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useEditMode, useRegisterCourseEditContext } from '../../../core/editmode/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useCourseIndexSidebar } from '../../courses/hooks/useCourseIndexSidebar.tsx'
import { useCanEditCourse } from '../../courses/hooks/useCoursePermissions.ts'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { looksLikeHtml } from '../../courses/utils/courseDraft.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { quizKeys } from '../../quizzes/hooks/useQuizQueries.ts'
import { editQuizRoute } from '../../quizzes/utils/routes.ts'
import { ActivityRegistryView } from '../chooser/ActivityRegistryView.tsx'
import { ActivityKindIcon } from '../components/ActivityKindIcon.tsx'
import { DeleteActivityDialog } from '../components/DeleteActivityDialog.tsx'
import { forumKeys } from '../forum/useForumQueries.ts'
import { useCanManageActivities } from '../hooks/useActivityPermissions.ts'
import { activityKeys, useActivityQuery } from '../hooks/useActivityQueries.ts'
import type { ActivityDetail } from '../types.ts'
import { activityKindLabel, activityRoute, editActivityRoute } from '../utils/format.ts'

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
  const { t, locale } = useI18n()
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

  // Keep Course Index sidebar live & highlighting the active activity!
  useCourseIndexSidebar({ course: course.data, activeActivityId: activity.id })

  const leave = async () => {
    await navigate(`/courses/${encodeURIComponent(activity.course_id)}`, { replace: true })
    client.removeQueries({ queryKey: activityKeys.detail(activity.id) })
    client.removeQueries({ queryKey: activityKeys.assignment(activity.id) })
    client.removeQueries({ queryKey: activityKeys.folderFiles(activity.id) })
    client.removeQueries({ queryKey: activityKeys.bookChapters(activity.id) })
    client.removeQueries({ queryKey: forumKeys.forum(activity.id) })
    client.removeQueries({ queryKey: quizKeys.detail(activity.id) })
  }

  const needsCourseContext = activity.kind === 'assignment' || activity.kind === 'quiz'
  const bodyLoadingLabel =
    activity.kind === 'quiz'
      ? t('quiz.view.loading')
      : activity.kind === 'assignment'
        ? t('assignment.loading')
        : activity.kind === 'folder'
          ? t('activity.folder.loading')
          : activity.kind === 'book'
            ? t('activity.book.loading')
            : activity.kind === 'forum'
              ? t('activity.forum.loading')
              : t('activity.loadingDetail')

  return (
    <div className="space-y-6">
      <BackToCourse courseId={activity.course_id} title={course.data?.title} />

      <header className="space-y-3 rounded-md border border-border bg-surface p-6 shadow-card">
        <div className="flex items-start gap-3.5">
          <ActivityKindIcon activity={activity} size="md" className="mt-1" />
          <div className="min-w-0 flex-1 space-y-1.5">
            <h1 className="font-display text-2xl leading-tight font-medium tracking-tight wrap-anywhere text-foreground sm:text-3xl">
              {activity.title}
            </h1>
            <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-text-muted">
              <span>{activityKindLabel(activity, locale)}</span>
              {!activity.is_visible && (
                <StatusIndicator label={t('course.sections.hiddenBadge')} />
              )}
            </p>
          </div>
        </div>

        {activity.summary !== '' && (
          <SafeContent
            content={activity.summary}
            format={activity.kind === 'forum' && looksLikeHtml(activity.summary) ? 'html' : 'text'}
            className="text-text-muted"
          />
        )}
        {canManage && effectiveEditMode && (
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
                to={
                  activity.kind === 'quiz'
                    ? editQuizRoute(activity.course_id, activity.id)
                    : editActivityRoute(activity)
                }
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
        )}
      </header>

      {needsCourseContext && course.isPending ? (
        // Who may grade depends on the course, so wait rather than flash a form.
        <p aria-live="polite" className="text-sm text-text-muted">
          {bodyLoadingLabel}
        </p>
      ) : (
        <Suspense
          fallback={
            <p aria-live="polite" className="text-sm text-text-muted">
              {bodyLoadingLabel}
            </p>
          }
        >
          <ActivityRegistryView
            activity={activity}
            categoryId={categoryId}
            courseMaxUploadBytes={course.data?.max_upload_bytes}
            canManage={canManage}
            effectiveEditMode={effectiveEditMode}
          />
        </Suspense>
      )}

      <ExtensionSlot
        name="activity.panel"
        context={{ courseId: activity.course_id, activityId: activity.id, kind: activity.kind }}
      />

      {deleting && (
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
  return (
    <div className="space-y-5">
      <BackToCourse courseId={courseId} />
      {status === 403 || status === 404 ? (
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
