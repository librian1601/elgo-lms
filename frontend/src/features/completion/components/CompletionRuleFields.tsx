import { useMemo } from 'react'
import { Checkbox, Disclosure, Input, RadioGroup } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { Activity } from '../../activities/types.ts'
import { activityKindLabel } from '../../activities/utils/format.ts'
import type { CompletionRuleMode } from '../types.ts'
import {
  activityCanBePrerequisite,
  activitySupportsGrade,
  activitySupportsSubmit,
} from '../utils/completionLogic.ts'
import type { CompletionFormDraft } from '../utils/completionLogic.ts'

export interface CompletionRuleFieldsProps {
  readonly activityKind: string
  readonly currentActivityId?: string
  readonly courseActivities: readonly Activity[]
  readonly value: CompletionFormDraft
  readonly onChange: (changes: Partial<CompletionFormDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly divided?: boolean
}

export function CompletionRuleFields({
  activityKind,
  currentActivityId,
  courseActivities,
  value,
  onChange,
  errors,
  divided = true,
}: CompletionRuleFieldsProps) {
  const { t, locale, formatNumber } = useI18n()

  const modeOptions: readonly RadioOption<CompletionRuleMode>[] = [
    {
      value: 'none',
      label: t('completion.form.modeNoneLabel'),
      hint: t('completion.form.modeNoneHint'),
    },
    {
      value: 'manual',
      label: t('completion.form.modeManualLabel'),
      hint: t('completion.form.modeManualHint'),
    },
    {
      value: 'auto',
      label: t('completion.form.modeAutoLabel'),
      hint: t('completion.form.modeAutoHint'),
    },
  ]

  const candidates = useMemo(
    () =>
      courseActivities.filter(
        (candidate) =>
          candidate.id !== currentActivityId && activityCanBePrerequisite(candidate.kind),
      ),
    [courseActivities, currentActivityId],
  )

  const selectedSet = useMemo(() => new Set(value.prerequisiteIds), [value.prerequisiteIds])
  const supportsSubmit = activitySupportsSubmit(activityKind)
  const supportsGrade = activitySupportsGrade(activityKind)

  const modeSummary =
    value.mode === 'manual'
      ? t('completion.form.sectionSummaryManual')
      : value.mode === 'auto'
        ? t('completion.form.sectionSummaryAuto')
        : null

  const summary =
    modeSummary === null && value.prerequisiteIds.length === 0
      ? t('completion.form.sectionSummaryNone')
      : value.prerequisiteIds.length > 0
        ? t('completion.form.sectionSummaryWithPrereqs', {
            mode: modeSummary ?? t('completion.form.modeNoneLabel'),
            count: formatNumber(value.prerequisiteIds.length),
          })
        : (modeSummary ?? t('completion.form.sectionSummaryNone'))

  const hasError =
    errors['mode'] !== undefined ||
    errors['min_grade_percent'] !== undefined ||
    errors['prerequisite_activity_ids'] !== undefined

  const togglePrereq = (activityId: string, checked: boolean) => {
    const next = checked
      ? [...value.prerequisiteIds.filter((id) => id !== activityId), activityId]
      : value.prerequisiteIds.filter((id) => id !== activityId)
    onChange({ prerequisiteIds: next })
  }

  return (
    <Disclosure
      title={t('completion.form.sectionTitle')}
      description={summary}
      divided={divided}
      forceOpen={hasError}
    >
      <div className="space-y-5">
        <RadioGroup
          legend={t('completion.form.modeLegend')}
          name="completion_mode"
          value={value.mode}
          options={modeOptions}
          onChange={(mode) => {
            if (mode === 'auto') {
              onChange({
                mode,
                requireView:
                  !value.requireView && !value.requireSubmit && !value.requireGrade
                    ? true
                    : value.requireView,
              })
            } else {
              onChange({
                mode,
                requireView: false,
                requireSubmit: false,
                requireGrade: false,
                minGradePercent: '',
              })
            }
          }}
        />
        {errors['mode'] !== undefined && (
          <p role="alert" className="text-xs font-medium text-danger">
            {errors['mode']}
          </p>
        )}

        {value.mode === 'auto' && (
          <fieldset className="space-y-3 border-t border-border pt-4">
            <legend className="text-sm font-medium text-foreground">
              {t('completion.form.conditionsLegend')}
            </legend>
            <div className="space-y-2.5">
              <Checkbox
                label={t('completion.form.requireView')}
                checked={value.requireView}
                onChange={(event) => onChange({ requireView: event.target.checked })}
              />
              {supportsSubmit && (
                <Checkbox
                  label={t('completion.form.requireSubmit')}
                  checked={value.requireSubmit}
                  onChange={(event) => onChange({ requireSubmit: event.target.checked })}
                />
              )}
              {supportsGrade && (
                <>
                  <Checkbox
                    label={t('completion.form.requireGrade')}
                    checked={value.requireGrade}
                    onChange={(event) =>
                      onChange({
                        requireGrade: event.target.checked,
                        ...(event.target.checked ? {} : { minGradePercent: '' }),
                      })
                    }
                  />
                  {value.requireGrade && (
                    <div className="max-w-xs ps-7">
                      <Input
                        label={t('completion.form.minGradeLabel')}
                        name="min_grade_percent"
                        type="number"
                        min={0}
                        max={100}
                        step="0.5"
                        value={value.minGradePercent}
                        onChange={(event) => onChange({ minGradePercent: event.target.value })}
                        hint={t('completion.form.minGradeHint')}
                        error={errors['min_grade_percent']}
                      />
                    </div>
                  )}
                </>
              )}
            </div>
          </fieldset>
        )}

        <fieldset className="space-y-2.5 border-t border-border pt-4">
          <legend className="text-sm font-medium text-foreground">
            {t('completion.form.prereqsTitle')}
          </legend>
          <p className="text-xs text-text-muted">{t('completion.form.prereqsHint')}</p>
          {errors['prerequisite_activity_ids'] !== undefined && (
            <p role="alert" className="text-xs font-medium text-danger">
              {errors['prerequisite_activity_ids']}
            </p>
          )}
          {candidates.length === 0 ? (
            <p className="text-xs text-text-muted">{t('completion.form.prereqsEmpty')}</p>
          ) : (
            <ul className="max-h-56 divide-y divide-border overflow-y-auto rounded-sm border border-border">
              {candidates.map((candidate) => (
                <li key={candidate.id} className="px-3 py-2">
                  <Checkbox
                    label={`${candidate.title} (${activityKindLabel(candidate, locale)})`}
                    checked={selectedSet.has(candidate.id)}
                    onChange={(event) => togglePrereq(candidate.id, event.target.checked)}
                  />
                </li>
              ))}
            </ul>
          )}
        </fieldset>
      </div>
    </Disclosure>
  )
}
