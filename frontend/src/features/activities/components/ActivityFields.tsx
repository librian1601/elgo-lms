import { Checkbox, FileInput, Input, Select, Textarea } from '../../../components/ui/index.ts'
import { QuizSettingsFields } from '../../quizzes/components/QuizSettingsFields.tsx'
import type { ActivityDraft } from '../utils/draft.ts'
import { SUBMISSION_TYPE_LABELS } from '../utils/format.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

const FORMAT_OPTIONS = [
  { value: 'markdown', label: 'Markdown' },
  { value: 'html', label: 'HTML' },
]

const SUBMISSION_TYPE_OPTIONS = Object.entries(SUBMISSION_TYPE_LABELS).map(([value, label]) => ({
  value,
  label,
}))

export interface ActivityFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  /** An existing file cannot be replaced, so editing hides the picker. */
  readonly editing: boolean
}

export function ActivityFields({ draft, onChange, errors, editing }: ActivityFieldsProps) {
  return (
    <>
      {draft.type === 'file' && !editing && (
        <FileInput
          label="File materi"
          name="file"
          hint="Maksimal 25 MB."
          error={errors['file']}
          onFileChange={(file) =>
            onChange(
              file !== null && draft.title.trim() === ''
                ? { file, title: file.name.replace(/\.[^.]+$/, '').slice(0, 200) }
                : { file },
            )
          }
        />
      )}
      {draft.type === 'file' && editing && (
        <p className="text-sm text-text-muted">
          File tidak dapat diganti. Untuk memakai file lain, hapus materi ini lalu unggah yang baru.
        </p>
      )}

      <Input
        label="Judul"
        name="title"
        value={draft.title}
        onChange={(event) => onChange({ title: event.target.value })}
        error={errors['title']}
        maxLength={200}
        autoComplete="off"
        required
      />

      {draft.type === 'url' && (
        <Input
          label="Alamat tautan"
          name="external_url"
          type="url"
          inputMode="url"
          value={draft.url}
          onChange={(event) => onChange({ url: event.target.value })}
          placeholder="https://contoh.ac.id/bacaan…"
          error={errors['external_url']}
          maxLength={2048}
          autoComplete="off"
          spellCheck={false}
          required
        />
      )}

      <Textarea
        label="Ringkasan (opsional)"
        name="summary"
        rows={2}
        value={draft.summary}
        onChange={(event) => onChange({ summary: event.target.value })}
        error={errors['summary']}
        maxLength={10000}
      />

      {draft.type === 'page' && (
        <>
          <Select
            label="Format isi"
            name="content_format"
            value={draft.contentFormat}
            options={FORMAT_OPTIONS}
            onChange={(event) =>
              onChange({ contentFormat: event.target.value === 'html' ? 'html' : 'markdown' })
            }
            error={errors['content_format']}
          />
          <Textarea
            label="Isi halaman"
            name="body"
            rows={12}
            value={draft.body}
            onChange={(event) => onChange({ body: event.target.value })}
            error={errors['body']}
            maxLength={100000}
          />
        </>
      )}

      {draft.type === 'assignment' && (
        <AssignmentFields draft={draft} onChange={onChange} errors={errors} />
      )}

      {draft.type === 'quiz' && (
        <QuizSettingsFields
          value={draft.quiz}
          onChange={(changes) => onChange({ quiz: { ...draft.quiz, ...changes } })}
          errors={errors}
        />
      )}

      <Checkbox
        label="Tampilkan kepada peserta didik"
        checked={draft.isVisible}
        onChange={(event) => onChange({ isVisible: event.target.checked })}
      />
    </>
  )
}

function AssignmentFields({ draft, onChange, errors }: Omit<ActivityFieldsProps, 'editing'>) {
  const acceptsFile = draft.submissionType !== 'text'

  return (
    <>
      <Textarea
        label="Instruksi (Markdown)"
        name="instructions"
        rows={8}
        value={draft.instructions}
        onChange={(event) => onChange({ instructions: event.target.value })}
        error={errors['instructions']}
        maxLength={100000}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <Select
          label="Jenis pengumpulan"
          name="submission_type"
          value={draft.submissionType}
          options={SUBMISSION_TYPE_OPTIONS}
          onChange={(event) => {
            const value = event.target.value
            onChange({ submissionType: value === 'text' || value === 'file' ? value : 'both' })
          }}
          error={errors['submission_type']}
        />
        <Input
          label="Nilai maksimal"
          name="max_score"
          inputMode="decimal"
          mono
          value={draft.maxScore}
          onChange={(event) => onChange({ maxScore: event.target.value })}
          error={errors['max_score']}
          autoComplete="off"
          required
        />
        <Input
          label="Tenggat (opsional)"
          name="due_at"
          type="datetime-local"
          mono
          hint={`Zona waktu ${TIME_ZONE}.`}
          value={draft.dueAt}
          onChange={(event) => onChange({ dueAt: event.target.value })}
          error={errors['due_at']}
        />
        {draft.allowLate && (
          <Input
            label="Batas akhir terlambat (opsional)"
            name="late_cutoff_at"
            type="datetime-local"
            mono
            hint="Setelah waktu ini tidak ada yang diterima."
            value={draft.lateCutoffAt}
            onChange={(event) => onChange({ lateCutoffAt: event.target.value })}
            error={errors['late_cutoff_at']}
          />
        )}
        {acceptsFile && (
          <Input
            label="Batas ukuran file (MB)"
            name="max_file_size_bytes"
            inputMode="decimal"
            mono
            hint="Paling besar 25 MB."
            value={draft.maxFileMb}
            onChange={(event) => onChange({ maxFileMb: event.target.value })}
            error={errors['max_file_size_bytes']}
            autoComplete="off"
          />
        )}
      </div>
      <Checkbox
        label="Terima pengumpulan setelah tenggat"
        hint="Pengumpulan setelah tenggat ditandai terlambat."
        checked={draft.allowLate}
        onChange={(event) => onChange({ allowLate: event.target.checked })}
      />
    </>
  )
}
