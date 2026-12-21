import { Eraser } from 'lucide-react'
import { useId } from 'react'
import { Button, cn, Input, Textarea } from '../../../../components/ui/index.ts'
import { SafeContent } from '../../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../../core/i18n/index.ts'
import type { AnswerPayload, AttemptQuestion } from '../../types.ts'
import { optionLetter } from '../../utils/format.ts'

const SHORT_ANSWER_MAX = 500
const ESSAY_MAX = 50_000

export interface AnswerControlsProps {
  readonly question: AttemptQuestion
  readonly number: number
  readonly answer: AnswerPayload | undefined
  readonly disabled: boolean
  readonly onChange: (answer: AnswerPayload) => void
}

const CHOICE_ROW = cn(
  'flex cursor-pointer items-start gap-3 px-3 py-3.5 transition-colors',
  'hover:bg-surface-muted has-checked:bg-surface-muted',
  'has-focus-visible:outline-2 has-focus-visible:-outline-offset-2 has-focus-visible:outline-primary',
  'has-disabled:cursor-not-allowed has-disabled:hover:bg-transparent',
)
const CHOICE_INPUT =
  'mt-1.5 h-4 w-4 shrink-0 cursor-pointer accent-primary focus-visible:outline-none disabled:cursor-not-allowed'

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
    <Button variant="ghost" size="sm" className="-ms-2.5" disabled={disabled} onClick={onClear}>
      <Eraser className="h-3.5 w-3.5" aria-hidden="true" />
      <span>{label}</span>
    </Button>
  )
}

function SingleChoice({ question, number, answer, disabled, onChange }: AnswerControlsProps) {
  const { t } = useI18n()
  const name = useId()
  const options = question.options ?? []
  return (
    <fieldset disabled={disabled} className="space-y-2">
      <legend className="sr-only">{t('exam.controls.singleLegend', { number })}</legend>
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
            <span
              aria-hidden="true"
              className="w-5 shrink-0 pt-0.5 font-mono text-sm text-text-muted"
            >
              {optionLetter(index)}
            </span>
            <SafeContent
              content={option.text}
              format="markdown"
              className="min-w-0 flex-1 text-base leading-relaxed"
            />
          </label>
        ))}
      </div>
      {answer?.option_id !== undefined && (
        <ClearButton
          disabled={disabled}
          onClear={() => onChange({})}
          label={t('exam.controls.clearChoice')}
        />
      )}
    </fieldset>
  )
}

function MultipleChoice({ question, answer, disabled, onChange }: AnswerControlsProps) {
  const { t, formatNumber } = useI18n()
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
      <legend className="text-sm text-text-muted">{t('exam.controls.multiLegend')}</legend>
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
            <span
              aria-hidden="true"
              className="w-5 shrink-0 pt-0.5 font-mono text-sm text-text-muted"
            >
              {optionLetter(index)}
            </span>
            <SafeContent
              content={option.text}
              format="markdown"
              className="min-w-0 flex-1 text-base leading-relaxed"
            />
          </label>
        ))}
      </div>
      {chosen.size > 0 && (
        <ClearButton
          disabled={disabled}
          onClear={() => onChange({})}
          label={t('exam.controls.clearChoices', { count: formatNumber(chosen.size) })}
        />
      )}
    </fieldset>
  )
}

function TrueFalse({ number, answer, disabled, onChange }: AnswerControlsProps) {
  const { t } = useI18n()
  const name = useId()
  const choices: readonly { readonly value: boolean; readonly label: string }[] = [
    { value: true, label: t('quiz.true') },
    { value: false, label: t('quiz.false') },
  ]
  return (
    <fieldset disabled={disabled} className="space-y-2">
      <legend className="sr-only">{t('exam.controls.tfLegend', { number })}</legend>
      <div className="grid gap-2.5 sm:grid-cols-2">
        {choices.map((choice) => (
          <label
            key={String(choice.value)}
            className={cn(
              CHOICE_ROW,
              'items-center rounded-sm border border-border px-4 has-checked:border-primary',
            )}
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
        <ClearButton
          disabled={disabled}
          onClear={() => onChange({})}
          label={t('exam.controls.clearChoice')}
        />
      )}
    </fieldset>
  )
}

function ShortAnswer({ answer, disabled, onChange }: AnswerControlsProps) {
  const { t, formatNumber } = useI18n()
  const text = answer?.text ?? ''
  return (
    <div className="max-w-xl">
      <Input
        label={t('exam.controls.shortAnswerLabel')}
        name="short_answer"
        value={text}
        maxLength={SHORT_ANSWER_MAX}
        disabled={disabled}
        autoComplete="off"
        spellCheck={false}
        placeholder={t('exam.controls.shortAnswerPlaceholder')}
        hint={t('exam.controls.shortAnswerHint', { max: formatNumber(SHORT_ANSWER_MAX) })}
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
  const { t, formatNumber } = useI18n()
  const text = answer?.text ?? ''
  const guidance = question.guidance?.trim() ?? ''
  return (
    <div className="space-y-4">
      {guidance !== '' && (
        <aside
          aria-label={t('exam.controls.guidanceTitle')}
          className="space-y-1.5 border-s-2 border-border ps-4"
        >
          <p className="text-xs font-medium text-text-muted">{t('exam.controls.guidanceTitle')}</p>
          <SafeContent content={guidance} format="markdown" className="text-sm text-text-muted" />
        </aside>
      )}
      <Textarea
        label={t('exam.controls.essayLabel')}
        name="essay"
        rows={14}
        value={text}
        maxLength={ESSAY_MAX}
        disabled={disabled}
        hint={t('exam.controls.charCount', {
          used: formatNumber(text.length),
          max: formatNumber(ESSAY_MAX),
        })}
        className="min-h-72 text-base leading-relaxed"
        onChange={(event) => {
          const value = event.target.value
          onChange(value === '' ? {} : { text: value })
        }}
      />
    </div>
  )
}

/** The answer controls for each kind of question. */
export function AnswerControls(props: AnswerControlsProps) {
  switch (props.question.kind) {
    // A weighted question is answered as a single choice; its weights never
    // reach the attempt.
    case 'mcq':
    case 'weighted_mcq':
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
