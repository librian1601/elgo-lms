import { useState } from 'react'
import { Checkbox, Input, Textarea } from '../../../components/ui/index.ts'
import { useSectionMutations } from '../hooks/useCourseQueries.ts'
import type { Section } from '../types.ts'
import { FormDialog } from './FormDialog.tsx'

export interface SectionDialogProps {
  readonly courseId: string
  /** Null appends a new section. */
  readonly section: Section | null
  readonly onClose: () => void
}

export function SectionDialog({ courseId, section, onClose }: SectionDialogProps) {
  const { create, update } = useSectionMutations(courseId)
  const [title, setTitle] = useState(section?.title ?? '')
  const [summary, setSummary] = useState(section?.summary ?? '')
  const [isVisible, setIsVisible] = useState(section?.is_visible ?? true)

  const submit = async () => {
    const body = { title, summary, is_visible: isVisible }
    if (section === null) {
      await create.mutateAsync(body)
    } else {
      await update.mutateAsync({ sectionId: section.id, body })
    }
  }

  return (
    <FormDialog
      title={section === null ? 'Tambah bagian' : 'Edit bagian'}
      submitLabel={section === null ? 'Tambah bagian' : 'Simpan perubahan'}
      errorByStatus={{ 403: 'Anda tidak berwenang mengubah materi kelas ini.' }}
      onSubmit={submit}
      onClose={onClose}
    >
      {(errors) => (
        <>
          <Input
            label="Judul bagian"
            name="title"
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            placeholder="Pekan 1: Pengantar…"
            error={errors['title']}
            maxLength={200}
            autoComplete="off"
            required
          />
          <Textarea
            label="Ringkasan (opsional)"
            name="summary"
            rows={5}
            value={summary}
            onChange={(event) => setSummary(event.target.value)}
            error={errors['summary']}
            maxLength={10000}
          />
          <Checkbox
            label="Tampilkan kepada peserta didik"
            checked={isVisible}
            onChange={(event) => setIsVisible(event.target.checked)}
          />
        </>
      )}
    </FormDialog>
  )
}
