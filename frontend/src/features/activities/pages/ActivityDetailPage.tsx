import { useQueryClient } from '@tanstack/react-query'
import { ArrowLeft } from 'lucide-react'
import { useState } from 'react'
import { Link, Navigate, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, StatusIndicator, buttonClassName } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useCourseIndexSidebar } from '../../courses/hooks/useCourseIndexSidebar.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { EditQuizDialog } from '../../quizzes/components/EditQuizDialog.tsx'
import { QuizView } from '../../quizzes/components/QuizView.tsx'
import { quizKeys } from '../../quizzes/hooks/useQuizQueries.ts'
import { ActivityContent } from '../components/ActivityContent.tsx'
import { ActivityKindIcon } from '../components/ActivityKindIcon.tsx'
import { AssignmentView } from '../components/AssignmentView.tsx'
import { DeleteActivityDialog } from '../components/DeleteActivityDialog.tsx'
import { useCanManageActivities } from '../hooks/useActivityPermissions.ts'
import { activityKeys, useActivityQuery } from '../hooks/useActivityQueries.ts'
import type { ActivityDetail } from '../types.ts'
import { activityKindLabel, activityRoute, editActivityRoute } from '../utils/format.ts'

function BackToCourse({ courseId, title }: { readonly courseId: string; readonly title?: string }) {
  const { locale } = useI18n()
  return (
    <Link
      to={`/courses/${encodeURIComponent(courseId)}`}
      className={buttonClassName('ghost', 'sm', '-ms-2.5 max-w-full')}
    >
      <ArrowLeft className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
      <span className="truncate">
        {title ?? (locale === 'en' ? 'Back to course' : 'Kembali ke kelas')}
      </span>
    </Link>
  )
}

function ActivityView({ activity }: { readonly activity: ActivityDetail }) {
  const { t, locale } = useI18n()
  const isEn = locale === 'en'
  const navigate = useNavigate()
  const client = useQueryClient()
  const course = useCourseQuery(activity.course_id)
  const categoryId = course.data?.category_id
  const canManage = useCanManageActivities(activity.course_id, categoryId)
  const returnTo = useReturnToState()
  // Quiz settings still open in a dialog; every other kind has its own edit page.
  const [dialog, setDialog] = useState<'edit-quiz' | 'delete' | null>(null)

  // Keep Course Index sidebar live & highlighting the active activity!
  useCourseIndexSidebar({ course: course.data, activeActivityId: activity.id })

  const leave = async () => {
    await navigate(`/courses/${encodeURIComponent(activity.course_id)}`, { replace: true })
    client.removeQueries({ queryKey: activityKeys.detail(activity.id) })
    client.removeQueries({ queryKey: activityKeys.assignment(activity.id) })
    client.removeQueries({ queryKey: quizKeys.detail(activity.id) })
  }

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
          <SafeContent content={activity.summary} format="text" className="text-text-muted" />
        )}
        {canManage && (
          <div className="flex flex-wrap gap-2 border-t border-border pt-4">
            {activity.kind === 'quiz' ? (
              <Button variant="secondary" size="sm" onClick={() => setDialog('edit-quiz')}>
                {t('common.edit')}
              </Button>
            ) : (
              <Link
                to={editActivityRoute(activity)}
                state={returnTo}
                className={buttonClassName('secondary', 'sm')}
              >
                {t('common.edit')}
              </Link>
            )}
            <Button variant="ghost-danger" size="sm" onClick={() => setDialog('delete')}>
              {t('common.delete')}
            </Button>
          </div>
        )}
      </header>

      {activity.kind !== 'assignment' && activity.kind !== 'quiz' ? (
        <ActivityContent activity={activity} />
      ) : course.isPending ? (
        // Who may grade depends on the course, so wait rather than flash a form.
        <p aria-live="polite" className="text-sm text-text-muted">
          {activity.kind === 'quiz'
            ? isEn
              ? 'Loading quiz…'
              : 'Memuat kuis…'
            : isEn
              ? 'Loading assignment…'
              : 'Memuat tugas…'}
        </p>
      ) : activity.kind === 'quiz' ? (
        <QuizView quizId={activity.id} courseId={activity.course_id} categoryId={categoryId} />
      ) : (
        <AssignmentView
          assignmentId={activity.id}
          courseId={activity.course_id}
          categoryId={categoryId}
        />
      )}

      <ExtensionSlot
        name="activity.panel"
        context={{ courseId: activity.course_id, activityId: activity.id, kind: activity.kind }}
      />

      {dialog === 'edit-quiz' && (
        <EditQuizDialog
          quizId={activity.id}
          courseId={activity.course_id}
          onClose={() => setDialog(null)}
        />
      )}
      {dialog === 'delete' && (
        <DeleteActivityDialog
          activity={activity}
          onDeleted={leave}
          onClose={() => setDialog(null)}
        />
      )}
    </div>
  )
}

export function ActivityDetailPage() {
  const { t, locale } = useI18n()
  const isEn = locale === 'en'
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
            {status === 403
              ? isEn
                ? 'You do not have access to this activity'
                : 'Anda belum punya akses ke materi ini'
              : isEn
                ? 'Activity not found'
                : 'Materi tidak ditemukan'}
          </h1>
          <p className="max-w-prose text-sm text-text-muted">
            {status === 403
              ? isEn
                ? 'This activity is open to enrolled participants. Open the course page to enrol, or contact the instructor.'
                : 'Materi terbuka untuk peserta yang terdaftar. Buka halaman kelas untuk mendaftar, atau hubungi pengajar.'
              : isEn
                ? 'This activity may have been deleted or hidden by the instructor.'
                : 'Materi mungkin sudah dihapus atau disembunyikan oleh pengajar.'}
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
