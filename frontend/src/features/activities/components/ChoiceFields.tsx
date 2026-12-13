import { ChevronDown, ChevronUp, Plus, X } from 'lucide-react'
import { useRef } from 'react'
import { Button, Checkbox, Input, Select } from '../../../components/ui/index.ts'
import type { SelectOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { ChoiceOptionDraft, ChoiceShowResults } from '../choice/types.ts'
import type { ActivityDraft } from '../utils/draft.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

export interface ChoiceFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
}

/** Dynamic option builder and visibility/window controls for Choice activities. */
export function ChoiceFields({ draft, onChange, errors }: ChoiceFieldsProps) {
  const { t } = useI18n()
  const nextKeyRef = useRef(100)

  const showResultsOptions: readonly SelectOption[] = [
    { value: 'after_answer', label: t('activity.choice.showResultsAfterAnswer') },
    { value: 'after_close', label: t('activity.choice.showResultsAfterClose') },
    { value: 'always', label: t('activity.choice.showResultsAlways') },
    { value: 'never', label: t('activity.choice.showResultsNever') },
  ]

  const updateOptions = (next: readonly ChoiceOptionDraft[]) => onChange({ choiceOptions: next })

  const updateRow = (index: number, patch: Partial<ChoiceOptionDraft>) => {
    const next = draft.choiceOptions.map((item, i) => (i === index ? { ...item, ...patch } : item))
    updateOptions(next)
  }

  const addOption = () => {
    if (draft.choiceOptions.length >= 50) {
      return
    }
    nextKeyRef.current += 1
    updateOptions([
      ...draft.choiceOptions,
      { key: `opt-new-${nextKeyRef.current}`, label: '', maxAnswers: '' },
    ])
  }

  const moveOption = (index: number, offset: -1 | 1) => {
    const next = [...draft.choiceOptions]
    const current = next[index]
    const target = next[index + offset]
    if (current === undefined || target === undefined) {
      return
    }
    next[index] = target
    next[index + offset] = current
    updateOptions(next)
  }

  const removeOption = (index: number) => {
    if (draft.choiceOptions.length <= 2) {
      return
    }
    updateOptions(draft.choiceOptions.filter((_, i) => i !== index))
  }

  return (
    <div className="space-y-6">
      <fieldset className="space-y-3 rounded-md border border-border bg-bg/40 p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <legend className="text-sm font-semibold text-foreground">
              {t('activity.choice.optionsLegend')}
            </legend>
            <p className="text-xs text-text-muted">{t('activity.choice.optionsHint')}</p>
          </div>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={draft.choiceOptions.length >= 50}
            onClick={addOption}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>{t('activity.choice.addOption')}</span>
          </Button>
        </div>

        {errors['options'] !== undefined && (
          <p role="alert" className="text-xs font-medium text-danger">
            {errors['options']}
          </p>
        )}

        <div className="space-y-3">
          {draft.choiceOptions.map((option, index) => (
            <div
              key={option.key}
              className="grid gap-3 rounded-sm border border-border bg-surface p-3 sm:grid-cols-[minmax(0,1fr)_9.5rem_auto] sm:items-end"
            >
              <Input
                label={t('activity.choice.optionLabel', { number: index + 1 })}
                name={`options[${index}].label`}
                value={option.label}
                onChange={(event) => updateRow(index, { label: event.target.value })}
                placeholder={t('activity.choice.optionPlaceholder')}
                error={errors[`options[${index}].label`]}
                maxLength={200}
                autoComplete="off"
                required
              />
              <Input
                label={t('activity.choice.optionQuotaLabel')}
                name={`options[${index}].max_answers`}
                type="number"
                inputMode="numeric"
                min={1}
                max={100000}
                step={1}
                value={option.maxAnswers}
                onChange={(event) => updateRow(index, { maxAnswers: event.target.value })}
                placeholder={t('activity.choice.optionQuotaPlaceholder')}
                error={errors[`options[${index}].max_answers`]}
              />
              <div className="flex items-center justify-end gap-0.5 pb-0.5">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={index === 0}
                  aria-label={t('activity.choice.moveOptionUp', { number: index + 1 })}
                  onClick={() => moveOption(index, -1)}
                >
                  <ChevronUp className="h-4 w-4" aria-hidden="true" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={index === draft.choiceOptions.length - 1}
                  aria-label={t('activity.choice.moveOptionDown', { number: index + 1 })}
                  onClick={() => moveOption(index, 1)}
                >
                  <ChevronDown className="h-4 w-4" aria-hidden="true" />
                </Button>
                <Button
                  type="button"
                  variant="ghost-danger"
                  size="sm"
                  disabled={draft.choiceOptions.length <= 2}
                  aria-label={t('activity.choice.removeOption', { number: index + 1 })}
                  onClick={() => removeOption(index)}
                >
                  <X className="h-4 w-4" aria-hidden="true" />
                </Button>
              </div>
            </div>
          ))}
        </div>
      </fieldset>

      <div className="space-y-4">
        <Checkbox
          label={t('activity.choice.allowMultipleLabel')}
          hint={t('activity.choice.allowMultipleHint')}
          checked={draft.choiceAllowMultiple}
          onChange={(event) => onChange({ choiceAllowMultiple: event.target.checked })}
        />
        <Checkbox
          label={t('activity.choice.allowUpdateLabel')}
          hint={t('activity.choice.allowUpdateHint')}
          checked={draft.choiceAllowUpdate}
          onChange={(event) => onChange({ choiceAllowUpdate: event.target.checked })}
        />
        <Select
          label={t('activity.choice.showResultsLabel')}
          name="show_results"
          value={draft.choiceShowResults}
          options={showResultsOptions}
          error={errors['show_results']}
          onChange={(event) =>
            onChange({ choiceShowResults: event.target.value as ChoiceShowResults })
          }
        />
        <Checkbox
          label={t('activity.choice.showNamesLabel')}
          hint={t('activity.choice.showNamesHint')}
          checked={draft.choiceShowNames}
          onChange={(event) => onChange({ choiceShowNames: event.target.checked })}
        />
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('activity.choice.openAtLabel')}
          name="open_at"
          type="datetime-local"
          value={draft.choiceOpenAt}
          onChange={(event) => onChange({ choiceOpenAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['open_at']}
        />
        <Input
          label={t('activity.choice.closeAtLabel')}
          name="close_at"
          type="datetime-local"
          value={draft.choiceCloseAt}
          onChange={(event) => onChange({ choiceCloseAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['close_at']}
        />
      </div>
    </div>
  )
}
