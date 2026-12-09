import { useState } from 'react'
import { useNavigate } from 'react-router'
import { RadioGroup } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { FormDialog } from '../../courses/components/FormDialog.tsx'
import { useActivityMutations } from '../hooks/useActivityQueries.ts'
import { EMPTY_DRAFT, toNewActivity } from '../utils/draft.ts'
import { activityRoute } from '../utils/format.ts'
import type { ActivityDraft, DraftType } from '../utils/draft.ts'
import { ActivityFields } from './ActivityFields.tsx'

const TYPE_OPTIONS: readonly RadioOption<DraftType>[] = [
  { value: 'file', label: 'File', hint: 'Modul, salindia, atau lembar kerja.' },
  { value: 'url', label: 'Tautan URL', hint: 'Video atau bacaan di situs lain.' },
  { value: 'page', label: 'Halaman Bacaan', hint: 'Ditulis dan dibaca di sini.' },
  { value: 'assignment', label: 'Tugas', hint: 'Peserta mengumpulkan, Anda menilai.' },
  { value: 'quiz', label: 'Kuis / Ujian', hint: 'Soal dari Bank Soal, berwaktu, dinilai otomatis.' },
]

const SUBMIT_LABELS: Readonly<Record<DraftType, string>> = {
  file: 'Unggah file',
  url: 'Tambah tautan',
  page: 'Tambah halaman',
  assignment: 'Buat tugas',
  quiz: 'Buat kuis',
}

export interface CreateActivityDialogProps {
  readonly courseId: string
  readonly sectionId: string
  readonly sectionTitle: string
  readonly onClose: () => void
}

export function CreateActivityDialog({
  courseId,
  sectionId,
  sectionTitle,
  onClose,
}: CreateActivityDialogProps) {
  const navigate = useNavigate()
  const { create } = useActivityMutations(courseId)
  const [draft, setDraft] = useState<ActivityDraft>(EMPTY_DRAFT)
  const change = (changes: Partial<ActivityDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  return (
    <FormDialog
      title="Tambah materi, tugas, atau kuis"
      description={`Ke bagian “${sectionTitle}”.`}
      size="lg"
      closeOnBackdrop={false}
      submitLabel={SUBMIT_LABELS[draft.type]}
      pendingLabel={draft.type === 'file' ? 'Mengunggah…' : 'Menyimpan…'}
      errorByStatus={{ 403: 'Anda tidak berwenang menambah materi di kelas ini.' }}
      onSubmit={async () => {
        const id = await create.mutateAsync({ sectionId, input: toNewActivity(draft) })
        if (draft.type === 'quiz') {
          // A new quiz has no questions yet: they are picked on its page.
          void navigate(activityRoute({ course_id: courseId, id }))
        }
      }}
      onClose={onClose}
    >
      {(errors) => (
        <>
          <RadioGroup
            legend="Jenis"
            name="type"
            value={draft.type}
            options={TYPE_OPTIONS}
            // The picker is remounted per type, so a chosen file is forgotten too.
            onChange={(type) => change({ type, file: null })}
          />
          <ActivityFields draft={draft} onChange={change} errors={errors} editing={false} />
        </>
      )}
    </FormDialog>
  )
}
