import { Checkbox, Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { GRADING_METHODS } from '../lesson/guards.ts'
import type { ActivityDraft } from '../utils/draft.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

export interface LessonFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly editing: boolean
}

/** Grading, attempts, review and time window of a lesson. */
export function LessonFields({ draft, onChange, errors, editing }: LessonFieldsProps) {
  const { t } = useI18n()

  return (
    <fieldset className="space-y-5">
      <legend className="sr-only">{t('activity.lesson.settingsLegend')}</legend>

      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('activity.field.maxScore')}
          name="max_score"
          inputMode="decimal"
          mono
          value={draft.lessonMaxScore}
          onChange={(event) => onChange({ lessonMaxScore: event.target.value })}
          hint={
            editing ? t('activity.lesson.maxScoreEditHint') : t('activity.lesson.maxScoreHint')
          }
          error={errors['max_score']}
          autoComplete="off"
          required
        />
        <Input
          label={t('activity.lesson.maxAttemptsLabel')}
          name="max_attempts"
          inputMode="numeric"
          mono
          value={draft.lessonMaxAttempts}
          onChange={(event) => onChange({ lessonMaxAttempts: event.target.value })}
          placeholder={t('activity.lesson.maxAttemptsPlaceholder')}
          hint={t('activity.lesson.maxAttemptsHint')}
          error={errors['max_attempts']}
          autoComplete="off"
        />
      </div>

      <Select
        label={t('activity.lesson.gradingMethodLabel')}
        name="grading_method"
        value={draft.lessonGradingMethod}
        options={GRADING_METHODS.map((method) => ({
          value: method,
          label: t(`activity.lesson.grading_${method}`),
        }))}
        onChange={(event) => {
          const method = GRADING_METHODS.find((item) => item === event.target.value)
          if (method !== undefined) {
            onChange({ lessonGradingMethod: method })
          }
        }}
        hint={t('activity.lesson.gradingMethodHint')}
        error={errors['grading_method']}
      />

      <Checkbox
        label={t('activity.lesson.allowReviewLabel')}
        hint={t('activity.lesson.allowReviewHint')}
        checked={draft.lessonAllowReview}
        onChange={(event) => onChange({ lessonAllowReview: event.target.checked })}
      />

      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('activity.lesson.openAtLabel')}
          name="open_at"
          type="datetime-local"
          value={draft.lessonOpenAt}
          onChange={(event) => onChange({ lessonOpenAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['open_at']}
        />
        <Input
          label={t('activity.lesson.closeAtLabel')}
          name="close_at"
          type="datetime-local"
          value={draft.lessonCloseAt}
          onChange={(event) => onChange({ lessonCloseAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['close_at']}
        />
      </div>

      {!editing && (
        <p className="text-sm text-text-muted">{t('activity.lesson.pagesAfterCreate')}</p>
      )}
    </fieldset>
  )
}
