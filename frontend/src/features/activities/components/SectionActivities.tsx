import { ChevronDown, ChevronUp, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, StatusIndicator, buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { EditQuizDialog } from '../../quizzes/components/EditQuizDialog.tsx'
import { useActivityMutations } from '../hooks/useActivityQueries.ts'
import type { Activity } from '../types.ts'
import {
  activityKindLabel,
  activityRoute,
  editActivityRoute,
  formatBytes,
  newActivityRoute,
} from '../utils/format.ts'
import { ActivityKindIcon } from './ActivityKindIcon.tsx'
import { DeleteActivityDialog } from './DeleteActivityDialog.tsx'

export interface SectionActivitiesProps {
  readonly courseId: string
  readonly sectionId: string
  readonly sectionTitle: string
  /** In position order. */
  readonly activities: readonly Activity[]
  readonly canManage: boolean
}

/** The activities of one section, and for teachers the tools to arrange them. */
export function SectionActivities({
  courseId,
  sectionId,
  sectionTitle,
  activities,
  canManage,
}: SectionActivitiesProps) {
  const { locale } = useI18n()
  const { reorder } = useActivityMutations(courseId)
  const returnTo = useReturnToState()
  // Quiz settings still open in a dialog; every other kind has its own edit page.
  const [editingQuiz, setEditingQuiz] = useState<Activity | null>(null)
  const [deleting, setDeleting] = useState<Activity | null>(null)

  const isEn = locale === 'en'

  const move = (index: number, offset: -1 | 1) => {
    const next = [...activities]
    const moved = next[index]
    const other = next[index + offset]
    if (moved === undefined || other === undefined) {
      return
    }
    next[index] = other
    next[index + offset] = moved
    reorder.mutate({ sectionId, ordered: next })
  }

  return (
    <div className="space-y-2">
      {reorder.isError && (
        <ErrorNotice
          message={
            toFormError(
              reorder.error,
              {
                400: isEn
                  ? 'The activity list changed. The latest order has been loaded—please try again.'
                  : 'Daftar materi sudah berubah. Urutan telah dimuat ulang, silakan coba lagi.',
                403: isEn
                  ? 'You do not have permission to reorder activities.'
                  : 'Anda tidak berwenang mengubah urutan materi.',
              },
              {},
              locale,
            ).message
          }
        />
      )}

      {activities.length > 0 && (
        <ul
          aria-label={isEn ? `Activities in ${sectionTitle}` : `Materi di ${sectionTitle}`}
          className="divide-y divide-border"
        >
          {activities.map((activity, index) => (
            <li
              key={activity.id}
              className="-mx-2 flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-sm px-2 py-2.5 transition-colors hover:bg-surface-muted/70"
            >
              <ActivityKindIcon activity={activity} size="md" />
              <div className="min-w-0 flex-1 basis-40">
                <Link
                  to={activityRoute(activity)}
                  className="rounded-sm text-sm font-medium wrap-anywhere text-foreground underline-offset-4 hover:text-primary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary sm:text-base"
                >
                  {activity.title}
                </Link>
                <p className="flex flex-wrap items-center gap-x-3 text-xs text-text-muted">
                  <span>{activityKindLabel(activity, locale)}</span>
                  {activity.resource?.file_size !== undefined && (
                    <span className="font-mono tabular-nums">
                      {formatBytes(activity.resource.file_size, locale)}
                    </span>
                  )}
                  {!activity.is_visible && (
                    <StatusIndicator
                      label={isEn ? 'Hidden from students' : 'Tersembunyi dari peserta didik'}
                    />
                  )}
                </p>
              </div>
              {canManage && (
                <div className="ms-auto flex items-center">
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={isEn ? `Move ${activity.title} up` : `Naikkan ${activity.title}`}
                    disabled={index === 0 || reorder.isPending}
                    onClick={() => move(index, -1)}
                  >
                    <ChevronUp className="h-4 w-4" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={isEn ? `Move ${activity.title} down` : `Turunkan ${activity.title}`}
                    disabled={index === activities.length - 1 || reorder.isPending}
                    onClick={() => move(index, 1)}
                  >
                    <ChevronDown className="h-4 w-4" aria-hidden="true" />
                  </Button>
                  {activity.kind === 'quiz' ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={isEn ? `Edit ${activity.title}` : `Edit ${activity.title}`}
                      onClick={() => setEditingQuiz(activity)}
                    >
                      <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                    </Button>
                  ) : (
                    <Link
                      to={editActivityRoute(activity)}
                      state={returnTo}
                      aria-label={isEn ? `Edit ${activity.title}` : `Edit ${activity.title}`}
                      className={buttonClassName('ghost', 'sm')}
                    >
                      <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                    </Link>
                  )}
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    aria-label={isEn ? `Delete ${activity.title}` : `Hapus ${activity.title}`}
                    onClick={() => setDeleting(activity)}
                  >
                    <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}

      {canManage && (
        <div className={activities.length > 0 ? 'border-t border-border pt-2' : undefined}>
          <Link
            to={newActivityRoute(courseId, sectionId)}
            state={returnTo}
            className={buttonClassName('ghost', 'sm', '-ms-2.5')}
            aria-label={
              isEn
                ? `Add material, assignment, or quiz to ${sectionTitle}`
                : `Tambah materi, tugas, atau kuis ke ${sectionTitle}`
            }
          >
            <Plus className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{isEn ? 'Add Activity / Assignment / Quiz' : 'Tambah Materi / Tugas / Kuis'}</span>
          </Link>
        </div>
      )}

      {editingQuiz !== null && (
        <EditQuizDialog
          quizId={editingQuiz.id}
          courseId={courseId}
          onClose={() => setEditingQuiz(null)}
        />
      )}
      {deleting !== null && (
        <DeleteActivityDialog activity={deleting} onClose={() => setDeleting(null)} />
      )}
    </div>
  )
}
