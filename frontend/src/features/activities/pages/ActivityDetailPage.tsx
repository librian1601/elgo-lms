import { ArrowLeft } from 'lucide-react'
import { useState } from 'react'
import { Link, Navigate, useNavigate, useParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError } from '../../../api/types.ts'
import { Button, buttonClassName, StatusIndicator } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { EditQuizDialog } from '../../quizzes/components/EditQuizDialog.tsx'
import { QuizView } from '../../quizzes/components/QuizView.tsx'
import { quizKeys } from '../../quizzes/hooks/useQuizQueries.ts'
import { ActivityContent } from '../components/ActivityContent.tsx'
import { AssignmentView } from '../components/AssignmentView.tsx'
import { DeleteActivityDialog } from '../components/DeleteActivityDialog.tsx'
import { EditActivityDialog } from '../components/EditActivityDialog.tsx'
import { useCanManageActivities } from '../hooks/useActivityPermissions.ts'
import { activityKeys, useActivityQuery } from '../hooks/useActivityQueries.ts'
import type { ActivityDetail } from '../types.ts'
import { activityKindLabel, activityRoute } from '../utils/format.ts'

function BackToCourse({ courseId, title }: { readonly courseId: string; readonly title?: string }) {
  return (
    <Link
      to={`/courses/${encodeURIComponent(courseId)}`}
      className={buttonClassName('ghost', 'sm', '-ml-2.5 max-w-full')}
    >
      <ArrowLeft className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
      <span className="truncate">{title ?? 'Kembali ke kelas'}</span>
    </Link>
  )
}

function ActivityView({ activity }: { readonly activity: ActivityDetail }) {
  const navigate = useNavigate()
  const client = useQueryClient()
  const course = useCourseQuery(activity.course_id)
  const categoryId = course.data?.category_id
  const canManage = useCanManageActivities(activity.course_id, categoryId)
  const [dialog, setDialog] = useState<'edit' | 'delete' | null>(null)

  const leave = async () => {
    await navigate(`/courses/${encodeURIComponent(activity.course_id)}`, { replace: true })
    client.removeQueries({ queryKey: activityKeys.detail(activity.id) })
    client.removeQueries({ queryKey: activityKeys.assignment(activity.id) })
    client.removeQueries({ queryKey: quizKeys.detail(activity.id) })
  }

  return (
    <div className="space-y-6">
      <BackToCourse courseId={activity.course_id} title={course.data?.title} />

      <header className="space-y-3">
        <h1 className="font-display text-3xl leading-tight font-medium tracking-tight wrap-anywhere text-foreground">
          {activity.title}
        </h1>
        <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-text-muted">
          <span>{activityKindLabel(activity)}</span>
          {!activity.is_visible && <StatusIndicator label="Tersembunyi dari peserta didik" />}
        </p>
        {activity.summary !== '' && (
          <SafeContent content={activity.summary} format="text" className="text-text-muted" />
        )}
        {canManage && (
          <div className="flex flex-wrap gap-2">
            <Button onClick={() => setDialog('edit')}>Edit</Button>
            <Button variant="ghost-danger" onClick={() => setDialog('delete')}>
              Hapus
            </Button>
          </div>
        )}
      </header>

      {activity.kind !== 'assignment' && activity.kind !== 'quiz' ? (
        <ActivityContent activity={activity} />
      ) : course.isPending ? (
        // Who may grade depends on the course, so wait rather than flash a form.
        <p aria-live="polite" className="text-sm text-text-muted">
          {activity.kind === 'quiz' ? 'Memuat kuis…' : 'Memuat tugas…'}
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

      {dialog === 'edit' &&
        (activity.kind === 'quiz' ? (
          <EditQuizDialog
            quizId={activity.id}
            courseId={activity.course_id}
            onClose={() => setDialog(null)}
          />
        ) : (
          <EditActivityDialog activity={activity} onClose={() => setDialog(null)} />
        ))}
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
        Memuat materi…
      </p>
    )
  }

  const status = query.error instanceof ApiError ? query.error.status : 0
  return (
    <div className="space-y-5">
      <BackToCourse courseId={courseId} />
      {status === 403 || status === 404 ? (
        <div className="space-y-2 border-y border-border py-8">
          <h1 className="font-display text-2xl font-medium text-foreground">
            {status === 403 ? 'Anda belum punya akses ke materi ini' : 'Materi tidak ditemukan'}
          </h1>
          <p className="max-w-prose text-sm text-text-muted">
            {status === 403
              ? 'Materi terbuka untuk peserta yang terdaftar. Buka halaman kelas untuk mendaftar, atau hubungi pengajar.'
              : 'Materi mungkin sudah dihapus atau disembunyikan oleh pengajar.'}
          </p>
        </div>
      ) : (
        <ErrorNotice
          message={toFormError(query.error).message}
          onRetry={() => void query.refetch()}
        />
      )}
    </div>
  )
}
