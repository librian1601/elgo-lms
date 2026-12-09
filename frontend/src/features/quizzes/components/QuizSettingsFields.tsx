import { Checkbox, Input, Select, Textarea } from '../../../components/ui/index.ts'
import { isShowResultsMode } from '../guards.ts'
import { RESULTS_MODE_LABELS } from '../utils/format.ts'
import type { QuizSettingsDraft } from '../utils/quizDraft.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

const RESULTS_OPTIONS = Object.entries(RESULTS_MODE_LABELS).map(([value, label]) => ({
  value,
  label,
}))

export interface QuizSettingsFieldsProps {
  readonly value: QuizSettingsDraft
  readonly onChange: (changes: Partial<QuizSettingsDraft>) => void
  readonly errors: Readonly<Record<string, string>>
}

/** The exam rules of a quiz, for creating and for editing. */
export function QuizSettingsFields({ value, onChange, errors }: QuizSettingsFieldsProps) {
  return (
    <>
      <Textarea
        label="Instruksi untuk peserta (Markdown)"
        name="instructions"
        rows={6}
        value={value.instructions}
        onChange={(event) => onChange({ instructions: event.target.value })}
        error={errors['instructions']}
        maxLength={100000}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label="Batas waktu (menit)"
          name="time_limit_seconds"
          inputMode="decimal"
          mono
          hint="Kosongkan bila tanpa batas waktu."
          value={value.timeLimitMinutes}
          onChange={(event) => onChange({ timeLimitMinutes: event.target.value })}
          error={errors['time_limit_seconds']}
          autoComplete="off"
        />
        <Input
          label="Jatah percobaan"
          name="max_attempts"
          inputMode="numeric"
          mono
          value={value.maxAttempts}
          onChange={(event) => onChange({ maxAttempts: event.target.value })}
          error={errors['max_attempts']}
          autoComplete="off"
          required
        />
        <Input
          label="Dibuka (opsional)"
          name="open_at"
          type="datetime-local"
          mono
          hint={`Zona waktu ${TIME_ZONE}.`}
          value={value.openAt}
          onChange={(event) => onChange({ openAt: event.target.value })}
          error={errors['open_at']}
        />
        <Input
          label="Ditutup (opsional)"
          name="close_at"
          type="datetime-local"
          mono
          hint="Ujian yang berjalan berakhir paling lambat saat ini."
          value={value.closeAt}
          onChange={(event) => onChange({ closeAt: event.target.value })}
          error={errors['close_at']}
        />
        <Input
          label="Nilai maksimal"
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
          label="Tampilkan hasil kepada peserta"
          name="show_results_mode"
          value={value.showResultsMode}
          options={RESULTS_OPTIONS}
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
          label="Acak urutan soal"
          hint="Setiap percobaan mendapat urutan sendiri."
          checked={value.shuffleQuestions}
          onChange={(event) => onChange({ shuffleQuestions: event.target.checked })}
        />
        <Checkbox
          label="Acak urutan opsi jawaban"
          checked={value.shuffleOptions}
          onChange={(event) => onChange({ shuffleOptions: event.target.checked })}
        />
      </div>
    </>
  )
}
