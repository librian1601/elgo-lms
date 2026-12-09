import { useState } from 'react'
import { Input, RadioGroup, Textarea } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { FormDialog } from '../../courses/components/FormDialog.tsx'
import { useQuestionMutations } from '../hooks/useQuizQueries.ts'
import type { Question, QuestionKind } from '../types.ts'
import { QUESTION_KIND_HINTS, QUESTION_KIND_LABELS } from '../utils/format.ts'
import {
  draftFromQuestion,
  EMPTY_QUESTION_DRAFT,
  toCreateQuestion,
  toUpdateQuestion,
} from '../utils/questionDraft.ts'
import type { QuestionDraft } from '../utils/questionDraft.ts'
import { QuestionPayloadFields } from './QuestionPayloadFields.tsx'

const KIND_OPTIONS: readonly RadioOption<QuestionKind>[] = (
  Object.keys(QUESTION_KIND_LABELS) as QuestionKind[]
).map((kind) => ({ value: kind, label: QUESTION_KIND_LABELS[kind], hint: QUESTION_KIND_HINTS[kind] }))

export interface QuestionDialogProps {
  readonly courseId: string
  /** Null adds a question. */
  readonly question: Question | null
  readonly onClose: () => void
}

export function QuestionDialog({ courseId, question, onClose }: QuestionDialogProps) {
  const { create, update } = useQuestionMutations(courseId)
  const [draft, setDraft] = useState<QuestionDraft>(() =>
    question === null ? EMPTY_QUESTION_DRAFT : draftFromQuestion(question),
  )
  const change = (changes: Partial<QuestionDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  return (
    <FormDialog
      title={question === null ? 'Tambah soal' : 'Edit soal'}
      description={
        question === null
          ? 'Soal disimpan di bank soal kelas ini dan dapat dipakai di beberapa kuis.'
          : 'Perubahan berlaku untuk ujian yang dikumpulkan sesudahnya.'
      }
      size="lg"
      closeOnBackdrop={false}
      submitLabel={question === null ? 'Simpan soal' : 'Simpan perubahan'}
      errorByStatus={{ 403: 'Anda tidak berwenang mengubah bank soal kelas ini.' }}
      onSubmit={async () => {
        if (question === null) {
          await create.mutateAsync(toCreateQuestion(draft))
        } else {
          await update.mutateAsync({ id: question.id, body: toUpdateQuestion(draft) })
        }
      }}
      onClose={onClose}
    >
      {(errors) => (
        <>
          {question === null ? (
            <RadioGroup
              legend="Jenis soal"
              name="kind"
              value={draft.kind}
              options={KIND_OPTIONS}
              onChange={(kind) => change({ kind })}
            />
          ) : (
            <p className="text-sm text-text-muted">
              Jenis soal:{' '}
              <span className="font-medium text-foreground">{QUESTION_KIND_LABELS[draft.kind]}</span>.
              Jenis tidak dapat diubah setelah soal dibuat.
            </p>
          )}

          <Textarea
            label="Pertanyaan (Markdown)"
            name="prompt"
            rows={5}
            value={draft.prompt}
            onChange={(event) => change({ prompt: event.target.value })}
            error={errors['prompt']}
            maxLength={20000}
            required
          />

          <QuestionPayloadFields draft={draft} onChange={change} errors={errors} />

          <div className="grid gap-4 sm:grid-cols-[10rem_minmax(0,1fr)]">
            <Input
              label="Poin bawaan"
              name="default_points"
              inputMode="decimal"
              mono
              value={draft.points}
              onChange={(event) => change({ points: event.target.value })}
              error={errors['default_points']}
              autoComplete="off"
              required
            />
            <Input
              label="Tag (opsional)"
              name="tags"
              hint="Pisahkan dengan koma, misalnya: aljabar, uts."
              value={draft.tags}
              onChange={(event) => change({ tags: event.target.value })}
              error={errors['tags']}
              autoComplete="off"
              spellCheck={false}
            />
          </div>
        </>
      )}
    </FormDialog>
  )
}
