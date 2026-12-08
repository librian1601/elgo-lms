import { useEffect, useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Button, FileInput, Textarea } from '../../../components/ui/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import { useSubmitMutation } from '../hooks/useSubmissionQueries.ts'
import type { AssignmentDetail, Submission } from '../types.ts'
import { formatBytes, invalidField } from '../utils/format.ts'

const SUBMIT_ERRORS_BY_CODE: Readonly<Record<string, string>> = {
  submissions_closed: 'Pengumpulan tugas sudah ditutup.',
  submission_graded: 'Tugas sudah dinilai dan tidak dapat diubah lagi.',
  validation_failed: 'Pengumpulan belum terkirim. Periksa isian di bawah.',
}

const SUBMIT_ERRORS_BY_STATUS: Readonly<Record<number, string>> = {
  403: 'Hanya peserta didik yang terdaftar aktif yang dapat mengumpulkan tugas ini.',
}

export interface SubmissionFormProps {
  readonly assignment: AssignmentDetail
  /** The work being replaced, if any. */
  readonly previous: Submission | null
  /** Held by the caller: after a refusal the form itself may disappear. */
  readonly error: FormError | null
  readonly onError: (error: FormError | null) => void
  /** The student started changing the work. */
  readonly onEdit: () => void
  readonly onSubmitted: () => void
  readonly onCancel?: () => void
}

export function SubmissionForm({
  assignment,
  previous,
  error,
  onError,
  onEdit,
  onSubmitted,
  onCancel,
}: SubmissionFormProps) {
  const formId = useId()
  const submit = useSubmitMutation(assignment.id)
  const acceptsText = assignment.submission_type !== 'file'
  const acceptsFile = assignment.submission_type !== 'text'
  const initialText = previous?.text_content ?? ''
  const [text, setText] = useState(initialText)
  const [file, setFile] = useState<File | null>(null)
  const fields = error?.fields ?? NO_FIELD_ERRORS

  // Warns before closing the tab on unsent work.
  const dirty = text !== initialText || file !== null
  useEffect(() => {
    if (!dirty) {
      return
    }
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  const oldFile = previous?.file_name
  const dropsFile = oldFile !== undefined && file === null

  const send = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    onError(null)
    try {
      if (file !== null && file.size > assignment.max_file_size_bytes) {
        throw invalidField(
          'file',
          `File melebihi batas ${formatBytes(assignment.max_file_size_bytes)}.`,
        )
      }
      await submit.mutateAsync({
        ...(acceptsText && text.trim() !== '' ? { text_content: text } : {}),
        ...(acceptsFile && file !== null ? { file } : {}),
      })
      onSubmitted()
    } catch (cause: unknown) {
      onError(toFormError(cause, SUBMIT_ERRORS_BY_STATUS, SUBMIT_ERRORS_BY_CODE))
      focusFirstInvalid(formId)
    }
  }

  return (
    <form id={formId} noValidate onSubmit={(event) => void send(event)} className="max-w-prose space-y-4">
      {error !== null && <ErrorNotice message={error.message} />}

      {oldFile !== undefined && (
        <p className="rounded-sm border border-warning bg-warning-soft px-4 py-3 text-sm wrap-anywhere text-warning-foreground">
          Mengirim ulang mengganti seluruh pengumpulan.{' '}
          {dropsFile
            ? `Jika Anda tidak melampirkan file baru, lampiran lama “${oldFile}” akan dihapus.`
            : `Lampiran lama “${oldFile}” akan diganti dengan file baru.`}
        </p>
      )}

      {acceptsText ? (
        <Textarea
          label="Jawaban teks"
          name="text_content"
          rows={10}
          value={text}
          onChange={(event) => {
            onEdit()
            setText(event.target.value)
          }}
          error={fields['text_content']}
          maxLength={100000}
        />
      ) : (
        // Keeps an error about text readable when there is no text box.
        fields['text_content'] !== undefined && <ErrorNotice message={fields['text_content']} />
      )}

      {acceptsFile ? (
        <FileInput
          label="Lampiran file"
          name="file"
          hint={`Satu file, maksimal ${formatBytes(assignment.max_file_size_bytes)}.`}
          error={fields['file']}
          onFileChange={(next) => {
            onEdit()
            setFile(next)
          }}
        />
      ) : (
        fields['file'] !== undefined && <ErrorNotice message={fields['file']} />
      )}

      <div className="flex flex-wrap items-center gap-2">
        <Button type="submit" variant="primary" loading={submit.isPending}>
          {submit.isPending
            ? 'Mengirim…'
            : previous === null
              ? 'Kumpulkan tugas'
              : dropsFile && assignment.submission_type !== 'file'
                ? 'Kirim ulang tanpa lampiran'
                : 'Kirim ulang'}
        </Button>
        {onCancel !== undefined && (
          <Button onClick={onCancel} disabled={submit.isPending}>
            Batal
          </Button>
        )}
      </div>
    </form>
  )
}
