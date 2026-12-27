import { Checkbox, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { ActivityDraft } from '../utils/draft.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

export interface FeedbackFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly editing: boolean
}

/** Anonymity, repetition, sharing and time window of a feedback survey. */
export function FeedbackFields({ draft, onChange, errors, editing }: FeedbackFieldsProps) {
  const { t } = useI18n()

  return (
    <fieldset className="space-y-5">
      <legend className="sr-only">{t('activity.feedback.settingsLegend')}</legend>
      <div className="space-y-4">
        <Checkbox
          label={t('activity.feedback.anonymousLabel')}
          hint={t('activity.feedback.anonymousHint')}
          checked={draft.feedbackAnonymous}
          onChange={(event) => onChange({ feedbackAnonymous: event.target.checked })}
        />
        <Checkbox
          label={t('activity.feedback.allowMultipleLabel')}
          hint={t('activity.feedback.allowMultipleHint')}
          checked={draft.feedbackAllowMultiple}
          onChange={(event) => onChange({ feedbackAllowMultiple: event.target.checked })}
        />
        <Checkbox
          label={t('activity.feedback.showSummaryLabel')}
          hint={t('activity.feedback.showSummaryHint')}
          checked={draft.feedbackShowSummary}
          onChange={(event) => onChange({ feedbackShowSummary: event.target.checked })}
        />
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('activity.feedback.openAtLabel')}
          name="open_at"
          type="datetime-local"
          value={draft.feedbackOpenAt}
          onChange={(event) => onChange({ feedbackOpenAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['open_at']}
        />
        <Input
          label={t('activity.feedback.closeAtLabel')}
          name="close_at"
          type="datetime-local"
          value={draft.feedbackCloseAt}
          onChange={(event) => onChange({ feedbackCloseAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['close_at']}
        />
      </div>

      {!editing && (
        <p className="text-sm text-text-muted">{t('activity.feedback.questionsAfterCreate')}</p>
      )}
    </fieldset>
  )
}
