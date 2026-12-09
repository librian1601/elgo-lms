import { ChevronDown, ChevronUp, Plus } from 'lucide-react'
import { useMemo, useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import { Button, StatusIndicator } from '../../../components/ui/index.ts'
import { SectionActivities } from '../../activities/components/SectionActivities.tsx'
import { useCourseActivitiesQuery, useViewerId } from '../../activities/hooks/useActivityQueries.ts'
import type { Activity } from '../../activities/types.ts'
import { useSectionMutations } from '../hooks/useCourseQueries.ts'
import type { Section } from '../types.ts'
import { toFormError } from '../utils/format.ts'
import { ConfirmDialog } from './ConfirmDialog.tsx'
import { ErrorNotice } from './Feedback.tsx'
import { SectionDialog } from './SectionDialog.tsx'

export interface SectionsPanelProps {
  readonly courseId: string
  readonly sections: readonly Section[]
  readonly canEdit: boolean
  readonly canManageActivities: boolean
}

const NO_ACTIVITIES: readonly Activity[] = []

/** Why the materials are not listed, when they are not. */
function ActivitiesNotice({ courseId }: { readonly courseId: string }) {
  const viewer = useViewerId()
  const query = useCourseActivitiesQuery(courseId)

  if (viewer === null) {
    return <p className="text-sm text-text-muted">Masuk untuk membuka materi dan tugas kelas ini.</p>
  }
  if (query.data !== undefined) {
    return null
  }
  if (query.isError) {
    return query.error instanceof ApiError && query.error.status === 403 ? (
      <p className="text-sm text-text-muted">
        Materi dan tugas terbuka setelah Anda terdaftar di kelas ini.
      </p>
    ) : (
      <ErrorNotice
        message={toFormError(query.error).message}
        onRetry={() => void query.refetch()}
      />
    )
  }
  return (
    <p aria-live="polite" className="text-sm text-text-muted">
      Memuat materi…
    </p>
  )
}

export function SectionsPanel({
  courseId,
  sections,
  canEdit,
  canManageActivities,
}: SectionsPanelProps) {
  const { remove, reorder } = useSectionMutations(courseId)
  // 'new' appends; a section edits it.
  const [editing, setEditing] = useState<Section | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Section | null>(null)
  const ordered = sections.toSorted((a, b) => a.position - b.position)
  const activities = useCourseActivitiesQuery(courseId).data?.items
  const bySection = useMemo(() => {
    const groups = new Map<string, Activity[]>()
    for (const activity of (activities ?? []).toSorted((a, b) => a.position - b.position)) {
      const group = groups.get(activity.section_id)
      if (group === undefined) {
        groups.set(activity.section_id, [activity])
      } else {
        group.push(activity)
      }
    }
    return groups
  }, [activities])

  const move = (index: number, offset: -1 | 1) => {
    const next = [...ordered]
    const moved = next[index]
    const other = next[index + offset]
    if (moved === undefined || other === undefined) {
      return
    }
    next[index] = other
    next[index + offset] = moved
    reorder.mutate(next)
  }

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Materi &amp; Silabus</h2>
      {reorder.isError && (
        <ErrorNotice
          message={
            toFormError(reorder.error, {
              400: 'Daftar bagian sudah berubah. Urutan telah dimuat ulang, silakan coba lagi.',
            }).message
          }
        />
      )}

      {ordered.length > 0 && <ActivitiesNotice courseId={courseId} />}

      {ordered.length === 0 ? (
        <p className="border-y border-border py-8 text-sm text-text-muted">
          {canEdit
            ? 'Silabus masih kosong. Tambahkan bagian pertama, misalnya satu bagian per pekan.'
            : 'Pengajar belum menambahkan materi.'}
        </p>
      ) : (
        <ol className="divide-y divide-border border-y border-border">
          {ordered.map((section, index) => (
            <li key={section.id} className="flex flex-wrap items-start gap-x-4 gap-y-2 py-4">
              <span aria-hidden="true" className="w-6 shrink-0 text-sm text-text-muted tabular-nums">
                {index + 1}
              </span>
              <div className="min-w-0 flex-1 basis-48 space-y-1">
                <h3 className="text-base font-semibold break-words text-foreground">
                  {section.title}
                </h3>
                {section.summary !== '' && (
                  <p className="max-w-prose text-sm break-words whitespace-pre-line text-text-muted">
                    {section.summary}
                  </p>
                )}
                {!section.is_visible && (
                  <StatusIndicator label="Tersembunyi dari peserta didik" />
                )}
              </div>
              {canEdit && (
                <div className="ml-auto flex items-center gap-1">
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Naikkan ${section.title}`}
                    disabled={index === 0 || reorder.isPending}
                    onClick={() => move(index, -1)}
                  >
                    <ChevronUp className="h-4 w-4" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Turunkan ${section.title}`}
                    disabled={index === ordered.length - 1 || reorder.isPending}
                    onClick={() => move(index, 1)}
                  >
                    <ChevronDown className="h-4 w-4" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Edit ${section.title}`}
                    onClick={() => setEditing(section)}
                  >
                    Edit
                  </Button>
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    aria-label={`Hapus ${section.title}`}
                    onClick={() => setDeleting(section)}
                  >
                    Hapus
                  </Button>
                </div>
              )}
              {activities !== undefined && (
                <div className="basis-full sm:pl-10">
                  <SectionActivities
                    courseId={courseId}
                    sectionId={section.id}
                    sectionTitle={section.title}
                    activities={bySection.get(section.id) ?? NO_ACTIVITIES}
                    canManage={canManageActivities}
                  />
                </div>
              )}
            </li>
          ))}
        </ol>
      )}

      {canEdit && (
        <Button onClick={() => setEditing('new')}>
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>Tambah bagian</span>
        </Button>
      )}

      {editing !== null && (
        <SectionDialog
          courseId={courseId}
          section={editing === 'new' ? null : editing}
          onClose={() => setEditing(null)}
        />
      )}

      {deleting !== null && (
        <ConfirmDialog
          title="Hapus bagian"
          confirmLabel="Hapus bagian"
          pendingLabel="Menghapus…"
          errorByStatus={{ 403: 'Anda tidak berwenang mengubah materi kelas ini.' }}
          errorByCode={{
            section_not_empty:
              'Bagian ini tidak dapat dihapus karena masih memiliki materi atau tugas di dalamnya.',
            section_has_student_records:
              'Bagian ini tidak dapat dihapus karena tugas atau kuis yang pernah dihapus darinya masih menyimpan pengumpulan, nilai, atau percobaan kuis siswa.',
          }}
          onConfirm={() => remove.mutateAsync(deleting.id)}
          onClose={() => setDeleting(null)}
        >
          <p>
            Hapus <span className="font-semibold">{deleting.title}</span> dari silabus? Tindakan ini
            tidak dapat dibatalkan.
          </p>
          <p className="text-text-muted">
            Materi yang pernah dihapus dari bagian ini ikut terhapus permanen. Bagian yang masih
            menyimpan pengumpulan tugas, nilai, atau percobaan kuis siswa tidak dapat dihapus.
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}
