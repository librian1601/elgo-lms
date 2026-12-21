import { ArrowDownWideNarrow, ArrowUpNarrowWide, Plus, X } from 'lucide-react'
import { useId } from 'react'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { RichTextEditorProps } from '../../../components/editor/RichTextEditor.tsx'
import {
  Button,
  Checkbox,
  cn,
  Input,
  RadioGroup,
  Select,
  Textarea,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { optionLetter } from '../utils/format.ts'
import { MAX_OPTIONS, nextOptionId } from '../utils/questionDraft.ts'
import type { OptionDraft, QuestionDraft } from '../utils/questionDraft.ts'
import {
  parseWeight,
  pointsFollowPreset,
  presetWeightInputs,
} from '../utils/weightedOptions.ts'
import type { WeightPresetDirection } from '../utils/weightedOptions.ts'

export interface QuestionPayloadFieldsProps {
  readonly draft: QuestionDraft
  readonly onChange: (changes: Partial<QuestionDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly onImageUpload?: RichTextEditorProps['onImageUpload']
  readonly imageMaxBytes?: number
}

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
function OptionsEditor({
  draft,
  onChange,
  errors,
  onImageUpload,
  imageMaxBytes,
}: QuestionPayloadFieldsProps) {
  const { t } = useI18n()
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
        draft.correctOptionId !== null && ids.has(draft.correctOptionId)
          ? draft.correctOptionId
          : null,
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
    <fieldset
      className="space-y-3"
      aria-describedby={error !== undefined ? `${id}-error` : undefined}
    >
      <legend className="text-sm font-medium text-foreground">
        {t('quiz.payload.optionsLegend')}
      </legend>
      <p className="text-xs text-text-muted">
        {multiple ? t('quiz.payload.optionsHintMulti') : t('quiz.payload.optionsHintSingle')}
      </p>
      <ol className="divide-y divide-border border-y border-border">
        {draft.options.map((option, index) => {
          const letter = optionLetter(index)
          const correct = multiple
            ? draft.correctOptionIds.includes(option.id)
            : draft.correctOptionId === option.id
          const optionLabelId = `${id}-option-${option.id}-label`
          return (
            <li
              key={option.id}
              className={cn(
                'flex items-start gap-2.5 py-3 transition-colors',
                correct && 'border-s-2 border-primary ps-2.5',
              )}
            >
              <label className="mt-1.5 flex shrink-0 cursor-pointer items-center gap-2 pe-1">
                <input
                  type={multiple ? 'checkbox' : 'radio'}
                  name={`${id}-correct`}
                  checked={correct}
                  onChange={() => toggleCorrect(option.id)}
                  className="h-4 w-4 cursor-pointer accent-primary"
                />
                <span className="sr-only">{t('quiz.payload.optionCorrectSr', { letter })}</span>
                <span
                  id={optionLabelId}
                  aria-label={t('quiz.payload.optionTextAria', { letter })}
                  className={cn(
                    'w-5 font-mono text-sm',
                    correct ? 'font-semibold text-primary' : 'text-text-muted',
                  )}
                >
                  {letter}
                </span>
              </label>
              <div className="min-w-0 flex-1">
                <RichTextEditor
                  compact
                  aria-labelledby={optionLabelId}
                  value={option.text}
                  placeholder={t('quiz.payload.optionPlaceholder', { letter })}
                  onChange={(html) =>
                    setOptions(
                      draft.options.map((item) =>
                        item.id === option.id ? { ...item, text: html } : item,
                      ),
                    )
                  }
                  onImageUpload={onImageUpload}
                  imageMaxBytes={imageMaxBytes}
                />
              </div>
              <Button
                variant="ghost"
                size="sm"
                className="mt-1 shrink-0 px-2"
                aria-label={t('quiz.payload.removeOptionAria', { letter })}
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
        className="-ms-2.5"
        disabled={draft.options.length >= MAX_OPTIONS}
        onClick={() =>
          setOptions([...draft.options, { id: nextOptionId(draft.options), text: '' }])
        }
      >
        <Plus className="h-3.5 w-3.5" aria-hidden="true" />
        <span>{t('quiz.payload.addOption')}</span>
      </Button>
    </fieldset>
  )
}

/**
 * The options of a weighted question, each with its weight, the presets that
 * weigh them by position, and the order lock.
 */
function WeightedOptionsEditor({
  draft,
  onChange,
  errors,
  onImageUpload,
  imageMaxBytes,
}: QuestionPayloadFieldsProps) {
  const { t } = useI18n()
  const id = useId()
  const error = errors['payload.options']
  const n = draft.options.length
  let highest = 0
  for (const option of draft.options) {
    highest = Math.max(highest, parseWeight(draft.weights[option.id] ?? '') ?? 0)
  }

  const setOptions = (options: readonly OptionDraft[]) => {
    const ids = new Set(options.map((option) => option.id))
    onChange({
      options,
      weights: Object.fromEntries(
        Object.entries(draft.weights).filter(([optionId]) => ids.has(optionId)),
      ),
    })
  }

  const applyPreset = (direction: WeightPresetDirection) => {
    const points = pointsFollowPreset(draft.points, n)
    onChange({
      weights: presetWeightInputs(draft.options, direction),
      ...(points !== null ? { points } : {}),
    })
  }

  return (
    <fieldset
      className="space-y-3"
      aria-describedby={error !== undefined ? `${id}-error` : `${id}-hint`}
    >
      <legend className="text-sm font-medium text-foreground">
        {t('quiz.payload.weightsLegend')}
      </legend>
      <p id={`${id}-hint`} className="text-xs text-text-muted">
        {t('quiz.payload.weightsHint')}
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <Button variant="secondary" size="sm" onClick={() => applyPreset('desc')} disabled={n < 2}>
          <ArrowDownWideNarrow className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('quiz.payload.presetDesc', { max: String(n) })}</span>
        </Button>
        <Button variant="secondary" size="sm" onClick={() => applyPreset('asc')} disabled={n < 2}>
          <ArrowUpNarrowWide className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('quiz.payload.presetAsc', { max: String(n) })}</span>
        </Button>
        <span className="text-xs text-text-muted">{t('quiz.payload.presetHint')}</span>
      </div>
      <ol className="divide-y divide-border border-y border-border">
        {draft.options.map((option, index) => {
          const letter = optionLetter(index)
          const raw = draft.weights[option.id] ?? ''
          const weight = parseWeight(raw)
          const best = weight !== null && highest > 0 && weight >= highest
          const optionLabelId = `${id}-option-${option.id}-label`
          return (
            <li
              key={option.id}
              className={cn(
                'flex items-start gap-2.5 py-3 transition-colors',
                best && 'border-s-2 border-primary ps-2.5',
              )}
            >
              <span
                id={optionLabelId}
                aria-label={t('quiz.payload.optionTextAria', { letter })}
                className={cn(
                  'mt-2 w-5 shrink-0 font-mono text-sm',
                  best ? 'font-semibold text-primary' : 'text-text-muted',
                )}
              >
                {letter}
              </span>
              <div className="min-w-0 flex-1">
                <RichTextEditor
                  compact
                  aria-labelledby={optionLabelId}
                  value={option.text}
                  placeholder={t('quiz.payload.optionPlaceholder', { letter })}
                  onChange={(html) =>
                    setOptions(
                      draft.options.map((item) =>
                        item.id === option.id ? { ...item, text: html } : item,
                      ),
                    )
                  }
                  onImageUpload={onImageUpload}
                  imageMaxBytes={imageMaxBytes}
                />
              </div>
              <div className="w-20 shrink-0">
                <Input
                  mono
                  inputMode="decimal"
                  autoComplete="off"
                  aria-label={t('quiz.payload.weightAria', { letter })}
                  placeholder={t('quiz.payload.weightLabel')}
                  value={raw}
                  aria-invalid={raw.trim() !== '' && weight === null ? true : undefined}
                  onChange={(event) =>
                    onChange({ weights: { ...draft.weights, [option.id]: event.target.value } })
                  }
                />
              </div>
              <Button
                variant="ghost"
                size="sm"
                className="mt-1 shrink-0 px-2"
                aria-label={t('quiz.payload.removeOptionAria', { letter })}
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
        className="-ms-2.5"
        disabled={draft.options.length >= MAX_OPTIONS}
        onClick={() =>
          setOptions([...draft.options, { id: nextOptionId(draft.options), text: '' }])
        }
      >
        <Plus className="h-3.5 w-3.5" aria-hidden="true" />
        <span>{t('quiz.payload.addOption')}</span>
      </Button>
      <Checkbox
        label={t('quiz.payload.lockOptionOrder')}
        hint={t('quiz.payload.lockOptionOrderHint')}
        checked={draft.lockOptionOrder}
        onChange={(event) => onChange({ lockOptionOrder: event.target.checked })}
      />
    </fieldset>
  )
}

/** The answer key and extras of each kind of question. */
export function QuestionPayloadFields(props: QuestionPayloadFieldsProps) {
  const { t } = useI18n()
  const { draft, onChange, errors } = props
  const id = useId()

  const scoringOptions = [
    { value: 'all_or_nothing', label: t('quiz.payload.scoringAllOrNothing') },
    { value: 'partial', label: t('quiz.payload.scoringPartial') },
  ]

  switch (draft.kind) {
    case 'mcq':
      return <OptionsEditor {...props} />
    case 'weighted_mcq':
      return <WeightedOptionsEditor {...props} />
    case 'multi_select':
      return (
        <>
          <OptionsEditor {...props} />
          <Select
            label={t('quiz.payload.scoringLabel')}
            name="scoring"
            value={draft.scoring}
            options={scoringOptions}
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
            legend={t('quiz.payload.trueFalseLegend')}
            name={`${id}-truth`}
            value={draft.correctAnswer === null ? '' : draft.correctAnswer ? 'true' : 'false'}
            options={[
              { value: 'true', label: t('quiz.true') },
              { value: 'false', label: t('quiz.false') },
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
            label={t('quiz.payload.acceptedAnswersLabel')}
            name="accepted_answers"
            rows={4}
            hint={t('quiz.payload.acceptedAnswersHint')}
            value={draft.acceptedAnswers}
            onChange={(event) => onChange({ acceptedAnswers: event.target.value })}
            error={errors['payload.accepted_answers']}
            spellCheck={false}
          />
          <Checkbox
            label={t('quiz.payload.caseSensitiveLabel')}
            checked={draft.caseSensitive}
            onChange={(event) => onChange({ caseSensitive: event.target.checked })}
          />
        </>
      )
    case 'essay':
      return (
        <>
          <RichTextEditor
            label={t('quiz.payload.guidanceLabel')}
            hint={t('quiz.payload.guidanceHint')}
            value={draft.guidance}
            onChange={(guidance) => onChange({ guidance })}
            error={errors['payload.guidance']}
            onImageUpload={props.onImageUpload}
            imageMaxBytes={props.imageMaxBytes}
          />
          <RichTextEditor
            label={t('quiz.payload.rubricLabel')}
            hint={t('quiz.payload.rubricHint')}
            value={draft.rubric}
            onChange={(rubric) => onChange({ rubric })}
            error={errors['payload.rubric']}
            onImageUpload={props.onImageUpload}
            imageMaxBytes={props.imageMaxBytes}
          />
        </>
      )
  }
}
