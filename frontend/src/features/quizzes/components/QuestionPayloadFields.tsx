import { Plus, X } from 'lucide-react'
import { useId } from 'react'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { RichTextEditorProps } from '../../../components/editor/RichTextEditor.tsx'
import { Button, Checkbox, cn, RadioGroup, Select, Textarea } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { optionLetter } from '../utils/format.ts'
import { MAX_OPTIONS, nextOptionId } from '../utils/questionDraft.ts'
import type { OptionDraft, QuestionDraft } from '../utils/questionDraft.ts'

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
function OptionsEditor({ draft, onChange, errors }: QuestionPayloadFieldsProps) {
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
      className="space-y-2"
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
          const hasMarkup = /<[a-z][\s\S]*>/i.test(option.text)
          return (
            <li key={option.id} className="space-y-1.5 py-2">
              <div className="flex items-center gap-2">
                <label className="flex shrink-0 cursor-pointer items-center gap-2 py-1 pe-1">
                  <input
                    type={multiple ? 'checkbox' : 'radio'}
                    name={`${id}-correct`}
                    checked={correct}
                    onChange={() => toggleCorrect(option.id)}
                    className="h-4 w-4 cursor-pointer accent-primary"
                  />
                  <span className="sr-only">{t('quiz.payload.optionCorrectSr', { letter })}</span>
                  <span aria-hidden="true" className="w-5 font-mono text-sm text-text-muted">
                    {letter}
                  </span>
                </label>
                <input
                  aria-label={t('quiz.payload.optionTextAria', { letter })}
                  name={`option-${option.id}`}
                  value={option.text}
                  maxLength={2000}
                  autoComplete="off"
                  placeholder={t('quiz.payload.optionPlaceholder', { letter })}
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
                  aria-label={t('quiz.payload.removeOptionAria', { letter })}
                  disabled={draft.options.length <= 2}
                  onClick={() => setOptions(draft.options.filter((item) => item.id !== option.id))}
                >
                  <X className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
              </div>
              {hasMarkup && (
                <div className="ms-12 flex items-center gap-2 rounded-sm border border-border bg-surface-muted/50 px-2.5 py-1.5">
                  <span className="shrink-0 text-xs text-text-muted">
                    {t('quiz.payload.optionPreviewLabel', { letter })}
                  </span>
                  <SafeContent
                    content={option.text}
                    format="markdown"
                    className="min-w-0 max-w-none text-xs [&_img]:max-h-14 [&_p]:m-0"
                  />
                </div>
              )}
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
