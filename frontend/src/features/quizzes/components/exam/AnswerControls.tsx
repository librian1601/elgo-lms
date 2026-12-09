import { Eraser } from 'lucide-react'
import { useId } from 'react'
import { Button, cn, Input, Textarea } from '../../../../components/ui/index.ts'
import { SafeContent } from '../../../../components/ui/SafeContent.tsx'
import type { AnswerPayload, AttemptQuestion } from '../../types.ts'
import { optionLetter } from '../../utils/format.ts'

const SHORT_ANSWER_MAX = 500
const ESSAY_MAX = 50_000
const COUNT_FORMATTER = new Intl.NumberFormat('id-ID')

export interface AnswerControlsProps {
  readonly question: AttemptQuestion
  readonly number: number
  readonly answer: AnswerPayload | undefined
  readonly disabled: boolean
  readonly onChange: (answer: AnswerPayload) => void
}

const CHOICE_ROW = cn(
  'flex cursor-pointer items-start gap-3 px-2 py-3 transition-colors',
  'hover:bg-surface-muted has-checked:bg-surface-muted',
  'has-focus-visible:outline-2 has-focus-visible:-outline-offset-2 has-focus-visible:outline-primary',
  'has-disabled:cursor-not-allowed has-disabled:hover:bg-transparent',
)
const CHOICE_INPUT = 'mt-1.5 h-4 w-4 shrink-0 cursor-pointer accent-primary focus-visible:outline-none disabled:cursor-not-allowed'

function ClearButton({
  disabled,
  onClear,
  label,
}: {
  readonly disabled: boolean
  readonly onClear: () => void
  readonly label: string
}) {
  return (
    <Button variant="ghost" size="sm" className="-ml-2.5" disabled={disabled} onClick={onClear}>
      <Eraser className="h-3.5 w-3.5" aria-hidden="true" />
      <span>{label}</span>
    </Button>
  )
}

function SingleChoice({ question, number, answer, disabled, onChange }: AnswerControlsProps) {
  const name = useId()
  const options = question.options ?? []
  return (
    <fieldset disabled={disabled} className="space-y-2">
      <legend className="sr-only">Pilihan jawaban soal {number}</legend>
      <div className="divide-y divide-border border-y border-border">
        {options.map((option, index) => (
          <label key={option.id} className={CHOICE_ROW}>
            <input
              type="radio"
              name={name}
              value={option.id}
              checked={answer?.option_id === option.id}
              onChange={() => onChange({ option_id: option.id })}
              className={CHOICE_INPUT}
            />
            <span aria-hidden="true" className="w-5 shrink-0 pt-0.5 font-mono text-sm text-text-muted">
              {optionLetter(index)}
            </span>
            <SafeContent content={option.text} format="markdown" className="min-w-0 flex-1 text-base" />
          </label>
        ))}
      </div>
      {answer?.option_id !== undefined && (
        <ClearButton disabled={disabled} onClear={() => onChange({})} label="Hapus pilihan" />
      )}
    </fieldset>
  )
}

function MultipleChoice({ question, answer, disabled, onChange }: AnswerControlsProps) {
  const options = question.options ?? []
  const chosen = new Set(answer?.option_ids ?? [])
  const toggle = (optionId: string) => {
    const next = new Set(chosen)
    if (next.has(optionId)) {
      next.delete(optionId)
    } else {
      next.add(optionId)
    }
    // Kept in the order shown, so the same choice always sends the same answer.
    const ids = options.map((option) => option.id).filter((id) => next.has(id))
    onChange(ids.length === 0 ? {} : { option_ids: ids })
  }
  return (
    <fieldset disabled={disabled} className="space-y-2">
      <legend className="text-sm text-text-muted">Pilih semua jawaban yang benar.</legend>
      <div className="divide-y divide-border border-y border-border">
        {options.map((option, index) => (
          <label key={option.id} className={CHOICE_ROW}>
            <input
              type="checkbox"
              value={option.id}
              checked={chosen.has(option.id)}
              onChange={() => toggle(option.id)}
              className={CHOICE_INPUT}
            />
            <span aria-hidden="true" className="w-5 shrink-0 pt-0.5 font-mono text-sm text-text-muted">
              {optionLetter(index)}
            </span>
            <SafeContent content={option.text} format="markdown" className="min-w-0 flex-1 text-base" />
          </label>
        ))}
      </div>
      {chosen.size > 0 && (
        <ClearButton
          disabled={disabled}
          onClear={() => onChange({})}
          label={`Hapus ${chosen.size} pilihan`}
        />
      )}
    </fieldset>
  )
}

function TrueFalse({ number, answer, disabled, onChange }: AnswerControlsProps) {
  const name = useId()
  const choices: readonly { readonly value: boolean; readonly label: string }[] = [
    { value: true, label: 'Benar' },
    { value: false, label: 'Salah' },
  ]
  return (
    <fieldset disabled={disabled} className="space-y-2">
      <legend className="sr-only">Jawaban soal {number}: benar atau salah</legend>
      <div className="grid gap-2 sm:grid-cols-2">
        {choices.map((choice) => (
          <label
            key={choice.label}
            className={cn(CHOICE_ROW, 'items-center rounded-sm border border-border px-4 has-checked:border-primary')}
          >
            <input
              type="radio"
              name={name}
              checked={answer?.value === choice.value}
              onChange={() => onChange({ value: choice.value })}
              className={cn(CHOICE_INPUT, 'mt-0')}
            />
            <span className="text-base font-medium text-foreground">{choice.label}</span>
          </label>
        ))}
      </div>
      {answer?.value !== undefined && (
        <ClearButton disabled={disabled} onClear={() => onChange({})} label="Hapus pilihan" />
      )}
    </fieldset>
  )
}

function ShortAnswer({ answer, disabled, onChange }: AnswerControlsProps) {
  const text = answer?.text ?? ''
  return (
    <div className="max-w-xl">
      <Input
        label="Jawaban Anda"
        name="short_answer"
        value={text}
        maxLength={SHORT_ANSWER_MAX}
        disabled={disabled}
        autoComplete="off"
        spellCheck={false}
        placeholder="Tulis jawaban singkat…"
        hint={`Maksimal ${SHORT_ANSWER_MAX} karakter.`}
        className="h-10 text-base"
        onChange={(event) => {
          const value = event.target.value
          onChange(value === '' ? {} : { text: value })
        }}
      />
    </div>
  )
}

function Essay({ question, answer, disabled, onChange }: AnswerControlsProps) {
  const text = answer?.text ?? ''
  const guidance = question.guidance?.trim() ?? ''
  return (
    <div className="space-y-4">
      {guidance !== '' && (
        <aside aria-label="Panduan menjawab" className="space-y-1.5 border-l-2 border-border pl-4">
          <p className="text-xs font-medium text-text-muted">Panduan menjawab</p>
          <SafeContent content={guidance} format="markdown" className="text-sm text-text-muted" />
        </aside>
      )}
      <Textarea
        label="Jawaban esai"
        name="essay"
        rows={14}
        value={text}
        maxLength={ESSAY_MAX}
        disabled={disabled}
        hint={`${COUNT_FORMATTER.format(text.length)} dari ${COUNT_FORMATTER.format(ESSAY_MAX)} karakter`}
        className="min-h-72 text-base leading-relaxed"
        onChange={(event) => {
          const value = event.target.value
          onChange(value === '' ? {} : { text: value })
        }}
      />
    </div>
  )
}

/** The answer controls for each of the five kinds of question. */
export function AnswerControls(props: AnswerControlsProps) {
  switch (props.question.kind) {
    case 'mcq':
      return <SingleChoice {...props} />
    case 'multi_select':
      return <MultipleChoice {...props} />
    case 'true_false':
      return <TrueFalse {...props} />
    case 'short_answer':
      return <ShortAnswer {...props} />
    case 'essay':
      return <Essay {...props} />
  }
}
