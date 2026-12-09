import { useState } from 'react'
import { Input, Textarea } from '../../../components/ui/index.ts'
import { FormDialog } from '../../courses/components/FormDialog.tsx'
import { useSetEntryMutation } from '../hooks/useGradebookQueries.ts'
import type { GradebookItem, GradeEntry, Participant } from '../types.ts'
import {
  formatDateTime,
  formatScore,
  invalidField,
  MAX_FEEDBACK_LENGTH,
  parseHundredths,
  SOURCE_LABELS,
} from '../utils/format.ts'

export interface EntryDialogProps {
  readonly courseId: string
  readonly item: GradebookItem
  readonly student: Participant
  readonly entry: GradeEntry | undefined
  readonly onClose: () => void
}

/** Sets or clears a teacher's grade for one cell, with its feedback. */
export function EntryDialog({ courseId, item, student, entry, onClose }: EntryDialogProps) {
  const save = useSetEntryMutation(courseId)
  const manual = item.source_type === 'manual'
  const [score, setScore] = useState(
    entry?.override_score === undefined ? '' : String(entry.override_score),
  )
  const [feedback, setFeedback] = useState(entry?.feedback ?? '')
  const range = `0–${formatScore(item.max_score)}`

  const submit = async () => {
    let overrideScore: number | null = null
    if (score.trim() !== '') {
      overrideScore = parseHundredths(score)
      if (overrideScore === null || overrideScore > item.max_score) {
        throw invalidField(
          'override_score',
          `Isi angka dari 0 sampai ${formatScore(item.max_score)}, maksimal dua desimal.`,
        )
      }
    }
    await save.mutateAsync({
      itemId: item.id,
      userId: student.id,
      body: { override_score: overrideScore, feedback },
    })
  }

  return (
    <FormDialog
      title={manual ? 'Nilai & Umpan Balik' : 'Sesuaikan Nilai & Umpan Balik'}
      description={`${item.title} untuk ${student.full_name}`}
      size="md"
      submitLabel="Simpan"
      closeOnBackdrop={false}
      errorByStatus={{
        403: 'Anda tidak berwenang mengubah nilai kelas ini.',
        404: 'Peserta atau item nilai tidak ditemukan. Mungkin sudah dihapus atau tidak lagi aktif di kelas ini.',
      }}
      onSubmit={submit}
      onClose={onClose}
    >
      {(fields) => (
        <>
          {!manual && (
            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 border-b border-border pb-4 text-sm">
              <dt className="text-text-muted">Nilai dari {SOURCE_LABELS[item.source_type].toLowerCase()}</dt>
              <dd className="font-mono text-foreground tabular-nums">
                {entry?.raw_score === undefined ? (
                  <span className="font-sans text-text-muted">Belum dinilai</span>
                ) : (
                  <>
                    {formatScore(entry.raw_score)}
                    <span className="text-text-muted"> / {formatScore(item.max_score)}</span>
                  </>
                )}
              </dd>
              {entry?.graded_at !== undefined && (
                <>
                  <dt className="text-text-muted">Dinilai</dt>
                  <dd className="font-mono text-foreground tabular-nums">
                    {formatDateTime(entry.graded_at)}
                  </dd>
                </>
              )}
              {entry?.overridden_at !== undefined && (
                <>
                  <dt className="text-text-muted">Disesuaikan</dt>
                  <dd className="font-mono text-foreground tabular-nums">
                    {formatDateTime(entry.overridden_at)}
                  </dd>
                </>
              )}
            </dl>
          )}
          <div className="sm:w-64">
            <Input
              label={manual ? `Nilai (${range})` : `Nilai pengganti (${range})`}
              hint={
                manual
                  ? 'Kosongkan untuk menghapus nilai.'
                  : 'Kosongkan untuk memakai nilai dari tugas atau kuis. Nilai pengganti tidak berubah saat dinilai ulang.'
              }
              name="override_score"
              inputMode="decimal"
              mono
              autoComplete="off"
              value={score}
              onChange={(event) => setScore(event.target.value)}
              error={fields['override_score']}
            />
          </div>
          <Textarea
            label="Umpan balik (opsional)"
            name="feedback"
            rows={5}
            maxLength={MAX_FEEDBACK_LENGTH}
            value={feedback}
            onChange={(event) => setFeedback(event.target.value)}
            error={fields['feedback']}
          />
        </>
      )}
    </FormDialog>
  )
}
