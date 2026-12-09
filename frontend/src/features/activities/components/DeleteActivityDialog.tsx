import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { useActivityMutations } from '../hooks/useActivityQueries.ts'
import type { Activity } from '../types.ts'

export interface DeleteActivityDialogProps {
  readonly activity: Activity
  readonly onDeleted?: () => Promise<void>
  readonly onClose: () => void
}

export function DeleteActivityDialog({ activity, onDeleted, onClose }: DeleteActivityDialogProps) {
  const { remove } = useActivityMutations(activity.course_id)
  const noun =
    activity.kind === 'assignment' ? 'tugas' : activity.kind === 'quiz' ? 'kuis' : 'materi'

  return (
    <ConfirmDialog
      title={`Hapus ${noun}`}
      confirmLabel={`Hapus ${noun}`}
      pendingLabel="Menghapus…"
      errorByStatus={{ 403: 'Anda tidak berwenang menghapus materi ini.' }}
      onConfirm={async () => {
        await remove.mutateAsync(activity.id)
        await onDeleted?.()
      }}
      onClose={onClose}
    >
      <p>
        Hapus <span className="font-semibold">{activity.title}</span> dari silabus?
      </p>
      {activity.kind === 'assignment' && (
        <p className="text-text-muted">
          Pengumpulan dan nilai peserta pada tugas ini tidak dapat lagi dibuka.
        </p>
      )}
      {activity.kind === 'quiz' && (
        <p className="text-text-muted">
          Percobaan dan nilai peserta pada kuis ini tidak dapat lagi dibuka. Soalnya tetap ada di
          Bank Soal.
        </p>
      )}
    </ConfirmDialog>
  )
}
