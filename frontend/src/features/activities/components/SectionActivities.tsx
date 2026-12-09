import {
  BookOpenText,
  ChevronDown,
  ChevronUp,
  ClipboardList,
  FileText,
  Link2,
  ListChecks,
  Pencil,
  Plus,
  Trash2,
} from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { Button, StatusIndicator } from '../../../components/ui/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { EditQuizDialog } from '../../quizzes/components/EditQuizDialog.tsx'
import { useActivityMutations } from '../hooks/useActivityQueries.ts'
import type { Activity } from '../types.ts'
import { activityKindLabel, activityRoute, formatBytes } from '../utils/format.ts'
import { CreateActivityDialog } from './CreateActivityDialog.tsx'
import { DeleteActivityDialog } from './DeleteActivityDialog.tsx'
import { EditActivityDialog } from './EditActivityDialog.tsx'

function KindIcon({ activity }: { readonly activity: Activity }) {
  const Icon =
    activity.kind === 'assignment'
      ? ClipboardList
      : activity.kind === 'quiz'
        ? ListChecks
        : activity.kind === 'page'
          ? BookOpenText
          : activity.resource?.resource_type === 'url'
            ? Link2
            : FileText
  return <Icon className="mt-1 h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
}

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
  const { reorder } = useActivityMutations(courseId)
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<Activity | null>(null)
  const [deleting, setDeleting] = useState<Activity | null>(null)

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
            toFormError(reorder.error, {
              400: 'Daftar materi sudah berubah. Urutan telah dimuat ulang, silakan coba lagi.',
              403: 'Anda tidak berwenang mengubah urutan materi.',
            }).message
          }
        />
      )}

      {activities.length > 0 && (
        <ul aria-label={`Materi di ${sectionTitle}`} className="divide-y divide-border border-t border-border">
          {activities.map((activity, index) => (
            <li key={activity.id} className="flex flex-wrap items-start gap-x-3 gap-y-1 py-2.5">
              <KindIcon activity={activity} />
              <div className="min-w-0 flex-1 basis-40">
                <Link
                  to={activityRoute(activity)}
                  className="rounded-sm text-base font-medium wrap-anywhere text-foreground underline-offset-4 hover:text-primary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                >
                  {activity.title}
                </Link>
                <p className="flex flex-wrap items-center gap-x-3 text-xs text-text-muted">
                  <span>{activityKindLabel(activity)}</span>
                  {activity.resource?.file_size !== undefined && (
                    <span className="font-mono tabular-nums">
                      {formatBytes(activity.resource.file_size)}
                    </span>
                  )}
                  {!activity.is_visible && <StatusIndicator label="Tersembunyi dari peserta didik" />}
                </p>
              </div>
              {canManage && (
                <div className="ml-auto flex items-center">
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Naikkan ${activity.title}`}
                    disabled={index === 0 || reorder.isPending}
                    onClick={() => move(index, -1)}
                  >
                    <ChevronUp className="h-4 w-4" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Turunkan ${activity.title}`}
                    disabled={index === activities.length - 1 || reorder.isPending}
                    onClick={() => move(index, 1)}
                  >
                    <ChevronDown className="h-4 w-4" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Edit ${activity.title}`}
                    onClick={() => setEditing(activity)}
                  >
                    <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    aria-label={`Hapus ${activity.title}`}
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
        <Button
          variant="ghost"
          size="sm"
          className="-ml-2.5"
          aria-label={`Tambah materi, tugas, atau kuis ke ${sectionTitle}`}
          onClick={() => setAdding(true)}
        >
          <Plus className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Tambah Materi / Tugas / Kuis</span>
        </Button>
      )}

      {adding && (
        <CreateActivityDialog
          courseId={courseId}
          sectionId={sectionId}
          sectionTitle={sectionTitle}
          onClose={() => setAdding(false)}
        />
      )}
      {editing !== null &&
        (editing.kind === 'quiz' ? (
          <EditQuizDialog
            quizId={editing.id}
            courseId={courseId}
            onClose={() => setEditing(null)}
          />
        ) : (
          <EditActivityDialog activity={editing} onClose={() => setEditing(null)} />
        ))}
      {deleting !== null && (
        <DeleteActivityDialog activity={deleting} onClose={() => setDeleting(null)} />
      )}
    </div>
  )
}
