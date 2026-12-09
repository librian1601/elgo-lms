import { Plus, X } from 'lucide-react'
import { useId } from 'react'
import { Button, Checkbox, cn, RadioGroup, Select, Textarea } from '../../../components/ui/index.ts'
import { optionLetter } from '../utils/format.ts'
import { MAX_OPTIONS, nextOptionId } from '../utils/questionDraft.ts'
import type { OptionDraft, QuestionDraft } from '../utils/questionDraft.ts'

export interface QuestionPayloadFieldsProps {
  readonly draft: QuestionDraft
  readonly onChange: (changes: Partial<QuestionDraft>) => void
  readonly errors: Readonly<Record<string, string>>
}

const SCORING_OPTIONS = [
  { value: 'all_or_nothing', label: 'Semua atau tidak sama sekali' },
  { value: 'partial', label: 'Sebagian (benar menambah, salah mengurangi)' },
]

function FieldError({ id, message }: { readonly id: string; readonly message: string | undefined }) {
  if (message === undefined || message === '') {
    return null
  }
  return (
    <p id={id} role="alert" className="text-xs text-danger">
      {message}
    </p>
  )
}

/** The options of an mcq or multi_select question, each marked right or not. */
function OptionsEditor({ draft, onChange, errors }: QuestionPayloadFieldsProps) {
  const id = useId()
  const multiple = draft.kind === 'multi_select'
  const error =
    errors['payload.options'] ??
    (multiple ? errors['payload.correct_option_ids'] : errors['payload.correct_option_id'])

  const setOptions = (options: readonly OptionDraft[]) => {
    const ids = new Set(options.map((option) => option.id))
    onChange({
      options,
      correctOptionId:
        draft.correctOptionId !== null && ids.has(draft.correctOptionId) ? draft.correctOptionId : null,
      correctOptionIds: draft.correctOptionIds.filter((correct) => ids.has(correct)),
    })
  }

  const toggleCorrect = (optionId: string) => {
    if (!multiple) {
      onChange({ correctOptionId: optionId })
      return
    }
    onChange({
      correctOptionIds: draft.correctOptionIds.includes(optionId)
        ? draft.correctOptionIds.filter((correct) => correct !== optionId)
        : [...draft.correctOptionIds, optionId],
    })
  }

  return (
    <fieldset className="space-y-2" aria-describedby={error !== undefined ? `${id}-error` : undefined}>
      <legend className="text-sm font-medium text-foreground">Opsi jawaban</legend>
      <p className="text-xs text-text-muted">
        {multiple
          ? 'Centang setiap opsi yang benar. Opsi kosong diabaikan.'
          : 'Pilih satu opsi yang benar. Opsi kosong diabaikan.'}
      </p>
      <ol className="divide-y divide-border border-y border-border">
        {draft.options.map((option, index) => {
          const letter = optionLetter(index)
          const correct = multiple
            ? draft.correctOptionIds.includes(option.id)
            : draft.correctOptionId === option.id
          return (
            <li key={option.id} className="flex items-center gap-2 py-2">
              <label className="flex shrink-0 cursor-pointer items-center gap-2 py-1 pr-1">
                <input
                  type={multiple ? 'checkbox' : 'radio'}
                  name={`${id}-correct`}
                  checked={correct}
                  onChange={() => toggleCorrect(option.id)}
                  className="h-4 w-4 cursor-pointer accent-primary"
                />
                <span className="sr-only">Opsi {letter} benar</span>
                <span aria-hidden="true" className="w-5 font-mono text-sm text-text-muted">
                  {letter}
                </span>
              </label>
              <input
                aria-label={`Teks opsi ${letter}`}
                name={`option-${option.id}`}
                value={option.text}
                maxLength={2000}
                autoComplete="off"
                placeholder={`Opsi ${letter}…`}
                onChange={(event) =>
                  setOptions(
                    draft.options.map((item) =>
                      item.id === option.id ? { ...item, text: event.target.value } : item,
                    ),
                  )
                }
                className={cn(
                  'block h-9 min-w-0 flex-1 rounded-sm border border-border bg-surface px-3 text-sm text-foreground placeholder:text-text-muted',
                  'focus:border-primary focus:outline-2 focus:outline-offset-0 focus:outline-primary',
                  correct && 'border-primary',
                )}
              />
              <Button
                variant="ghost"
                size="sm"
                className="shrink-0 px-2"
                aria-label={`Hapus opsi ${letter}`}
                disabled={draft.options.length <= 2}
                onClick={() => setOptions(draft.options.filter((item) => item.id !== option.id))}
              >
                <X className="h-3.5 w-3.5" aria-hidden="true" />
              </Button>
            </li>
          )
        })}
      </ol>
      <FieldError id={`${id}-error`} message={error} />
      <Button
        variant="ghost"
        size="sm"
        className="-ml-2.5"
        disabled={draft.options.length >= MAX_OPTIONS}
        onClick={() =>
          setOptions([...draft.options, { id: nextOptionId(draft.options), text: '' }])
        }
      >
        <Plus className="h-3.5 w-3.5" aria-hidden="true" />
        <span>Tambah opsi</span>
      </Button>
    </fieldset>
  )
}

/** The answer key and extras of each kind of question. */
export function QuestionPayloadFields(props: QuestionPayloadFieldsProps) {
  const { draft, onChange, errors } = props
  const id = useId()

  switch (draft.kind) {
    case 'mcq':
      return <OptionsEditor {...props} />
    case 'multi_select':
      return (
        <>
          <OptionsEditor {...props} />
          <Select
            label="Cara penilaian"
            name="scoring"
            value={draft.scoring}
            options={SCORING_OPTIONS}
            onChange={(event) =>
              onChange({ scoring: event.target.value === 'partial' ? 'partial' : 'all_or_nothing' })
            }
            error={errors['payload.scoring']}
          />
        </>
      )
    case 'true_false':
      return (
        <div className="space-y-1.5">
          <RadioGroup
            legend="Jawaban yang benar"
            name={`${id}-truth`}
            value={draft.correctAnswer === null ? '' : draft.correctAnswer ? 'true' : 'false'}
            options={[
              { value: 'true', label: 'Benar' },
              { value: 'false', label: 'Salah' },
            ]}
            onChange={(value) => onChange({ correctAnswer: value === 'true' })}
          />
          <FieldError id={`${id}-truth-error`} message={errors['payload.correct_answer']} />
        </div>
      )
    case 'short_answer':
      return (
        <>
          <Textarea
            label="Jawaban yang diterima"
            name="accepted_answers"
            rows={4}
            hint="Satu jawaban per baris. Spasi di awal dan akhir diabaikan."
            value={draft.acceptedAnswers}
            onChange={(event) => onChange({ acceptedAnswers: event.target.value })}
            error={errors['payload.accepted_answers']}
            spellCheck={false}
          />
          <Checkbox
            label="Bedakan huruf besar dan kecil"
            checked={draft.caseSensitive}
            onChange={(event) => onChange({ caseSensitive: event.target.checked })}
          />
        </>
      )
    case 'essay':
      return (
        <>
          <Textarea
            label="Panduan untuk peserta (opsional, Markdown)"
            name="guidance"
            rows={4}
            hint="Tampil di bawah soal saat ujian."
            value={draft.guidance}
            onChange={(event) => onChange({ guidance: event.target.value })}
            error={errors['payload.guidance']}
            maxLength={20000}
          />
          <Textarea
            label="Rubrik penilaian (opsional, Markdown)"
            name="rubric"
            rows={5}
            hint="Hanya terlihat oleh pengajar saat menilai."
            value={draft.rubric}
            onChange={(event) => onChange({ rubric: event.target.value })}
            error={errors['payload.rubric']}
            maxLength={20000}
          />
        </>
      )
  }
}
