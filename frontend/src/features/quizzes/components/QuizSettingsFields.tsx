import { Checkbox, Input, Select, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { isShowResultsMode } from '../guards.ts'
import type { ShowResultsMode } from '../types.ts'
import { getResultsModeLabel } from '../utils/format.ts'
import { UNLIMITED_ATTEMPTS } from '../utils/quizDraft.ts'
import type { QuizSettingsDraft } from '../utils/quizDraft.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone
const RESULTS_MODES: readonly ShowResultsMode[] = ['immediately', 'after_close', 'never']
const ATTEMPT_CHOICES: readonly number[] = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]

export interface QuizSettingsFieldsProps {
  readonly value: QuizSettingsDraft
  readonly onChange: (changes: Partial<QuizSettingsDraft>) => void
  readonly errors: Readonly<Record<string, string>>
}

/** The exam rules of a quiz, for creating and for editing. */
export function QuizSettingsFields({ value, onChange, errors }: QuizSettingsFieldsProps) {
  const { t, locale, formatNumber } = useI18n()
  const resultsOptions = RESULTS_MODES.map((mode) => ({
    value: mode,
    label: getResultsModeLabel(mode, locale),
  }))
  // Unlimited, the common counts, and whatever the quiz has now.
  const counts = new Set(ATTEMPT_CHOICES)
  const current = Number(value.maxAttempts)
  if (Number.isInteger(current) && current > 0) {
    counts.add(current)
  }
  const attemptOptions = [
    { value: String(UNLIMITED_ATTEMPTS), label: t('quiz.settings.attemptsUnlimited') },
    ...[...counts]
      .sort((a, b) => a - b)
      .map((count) => ({
        value: String(count),
        label: t('quiz.view.attemptsTimes', { count: formatNumber(count) }),
      })),
  ]

  return (
    <>
      <Textarea
        label={t('quiz.settings.instructions')}
        name="instructions"
        rows={6}
        value={value.instructions}
        onChange={(event) => onChange({ instructions: event.target.value })}
        error={errors['instructions']}
        maxLength={100000}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('quiz.settings.timeLimit')}
          name="time_limit_seconds"
          inputMode="decimal"
          mono
          hint={t('quiz.settings.timeLimitHint')}
          value={value.timeLimitMinutes}
          onChange={(event) => onChange({ timeLimitMinutes: event.target.value })}
          error={errors['time_limit_seconds']}
          autoComplete="off"
        />
        <Select
          label={t('quiz.settings.maxAttempts')}
          name="max_attempts"
          value={value.maxAttempts}
          options={attemptOptions}
          onChange={(event) => onChange({ maxAttempts: event.target.value })}
          error={errors['max_attempts']}
        />
        <Input
          label={t('quiz.settings.openAt')}
          name="open_at"
          type="datetime-local"
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          value={value.openAt}
          onChange={(event) => onChange({ openAt: event.target.value })}
          error={errors['open_at']}
        />
        <Input
          label={t('quiz.settings.closeAt')}
          name="close_at"
          type="datetime-local"
          hint={t('quiz.settings.closeAtHint')}
          value={value.closeAt}
          onChange={(event) => onChange({ closeAt: event.target.value })}
          error={errors['close_at']}
        />
        <Input
          label={t('activity.field.maxScore')}
          name="max_score"
          inputMode="decimal"
          mono
          value={value.maxScore}
          onChange={(event) => onChange({ maxScore: event.target.value })}
          error={errors['max_score']}
          autoComplete="off"
          required
        />
        <Select
          label={t('quiz.settings.showResults')}
          name="show_results_mode"
          value={value.showResultsMode}
          options={resultsOptions}
          onChange={(event) => {
            const mode = event.target.value
            if (isShowResultsMode(mode)) {
              onChange({ showResultsMode: mode })
            }
          }}
          error={errors['show_results_mode']}
        />
      </div>
      <div className="space-y-2">
        <Checkbox
          label={t('quiz.settings.shuffleQuestions')}
          hint={t('quiz.settings.shuffleQuestionsHint')}
          checked={value.shuffleQuestions}
          onChange={(event) => onChange({ shuffleQuestions: event.target.checked })}
        />
        <Checkbox
          label={t('quiz.settings.shuffleOptions')}
          checked={value.shuffleOptions}
          onChange={(event) => onChange({ shuffleOptions: event.target.checked })}
        />
      </div>
    </>
  )
}
