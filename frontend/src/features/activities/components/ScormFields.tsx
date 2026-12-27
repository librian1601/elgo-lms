import { FileInput, Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { SCORM_GRADING_METHODS } from '../scorm/guards.ts'
import type { ScormPackage } from '../scorm/types.ts'
import type { ActivityDraft } from '../utils/draft.ts'
import { formatBytes, formatDateTime } from '../utils/format.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

export interface ScormFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly editing: boolean
  /** Largest package the course accepts. */
  readonly limitBytes: number
}

function CurrentPackage({ current }: { readonly current: ScormPackage }) {
  const { t, locale, formatNumber } = useI18n()
  const facts: readonly (readonly [string, string])[] = [
    [t('activity.scorm.factVersion'), t('activity.scorm.version', { version: current.version })],
    [t('activity.scorm.factScos'), formatNumber(current.sco_count)],
    [t('activity.scorm.factFile'), `${current.filename} (${formatBytes(current.size, locale)})`],
    [t('activity.scorm.factTitle'), current.manifest_title === '' ? '–' : current.manifest_title],
    [
      t('activity.scorm.factContent'),
      t('activity.scorm.contentSummary', {
        files: formatNumber(current.file_count),
        size: formatBytes(current.total_extracted_bytes, locale),
      }),
    ],
    [t('activity.scorm.factUploaded'), formatDateTime(current.uploaded_at, locale)],
  ]

  return (
    <section
      aria-label={t('activity.scorm.currentPackage')}
      className="rounded-sm border border-border bg-surface-muted/50 p-4"
    >
      <h3 className="text-sm font-medium text-foreground">{t('activity.scorm.currentPackage')}</h3>
      <dl className="mt-2 grid gap-x-4 gap-y-1.5 text-sm sm:grid-cols-[auto_1fr]">
        {facts.map(([label, value]) => (
          <div key={label} className="sm:contents">
            <dt className="text-text-muted">{label}</dt>
            <dd className="min-w-0 wrap-anywhere text-foreground">{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

/** The package of a SCORM activity with its grading, attempts and time window. */
export function ScormFields({ draft, onChange, errors, editing, limitBytes }: ScormFieldsProps) {
  const { t, locale } = useI18n()
  const size = formatBytes(limitBytes, locale)

  return (
    <fieldset className="space-y-5">
      <legend className="sr-only">{t('activity.scorm.settingsLegend')}</legend>

      {draft.scormPackage !== null && <CurrentPackage current={draft.scormPackage} />}
      <FileInput
        label={editing ? t('activity.scorm.replaceLabel') : t('activity.scorm.fileLabel')}
        name="file"
        accept=".zip,application/zip,application/x-zip-compressed"
        hint={
          editing ? t('activity.scorm.replaceHint', { size }) : t('activity.scorm.fileHint', { size })
        }
        error={errors['file']}
        required={!editing}
        onFileChange={(file) =>
          onChange(
            file !== null && draft.title.trim() === ''
              ? { file, title: file.name.replace(/\.[^.]+$/, '').slice(0, 200) }
              : { file },
          )
        }
      />

      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('activity.field.maxScore')}
          name="max_score"
          inputMode="decimal"
          mono
          value={draft.scormMaxScore}
          onChange={(event) => onChange({ scormMaxScore: event.target.value })}
          hint={editing ? t('activity.scorm.maxScoreEditHint') : t('activity.scorm.maxScoreHint')}
          error={errors['max_score']}
          autoComplete="off"
          required
        />
        <Input
          label={t('activity.scorm.passingScoreLabel')}
          name="passing_score"
          inputMode="decimal"
          mono
          value={draft.scormPassingScore}
          onChange={(event) => onChange({ scormPassingScore: event.target.value })}
          placeholder={t('activity.scorm.passingScorePlaceholder')}
          hint={t('activity.scorm.passingScoreHint')}
          error={errors['passing_score']}
          autoComplete="off"
        />
        <Input
          label={t('activity.scorm.maxAttemptsLabel')}
          name="max_attempts"
          inputMode="numeric"
          mono
          value={draft.scormMaxAttempts}
          onChange={(event) => onChange({ scormMaxAttempts: event.target.value })}
          placeholder={t('activity.scorm.unlimited')}
          hint={t('activity.scorm.maxAttemptsHint')}
          error={errors['max_attempts']}
          autoComplete="off"
        />
        <Select
          label={t('activity.scorm.gradingMethodLabel')}
          name="grading_method"
          value={draft.scormGradingMethod}
          options={SCORM_GRADING_METHODS.map((method) => ({
            value: method,
            label: t(`activity.scorm.grading_${method}`),
          }))}
          onChange={(event) => {
            const method = SCORM_GRADING_METHODS.find((item) => item === event.target.value)
            if (method !== undefined) {
              onChange({ scormGradingMethod: method })
            }
          }}
          hint={t('activity.scorm.gradingMethodHint')}
          error={errors['grading_method']}
        />
        <Input
          label={t('activity.scorm.openAtLabel')}
          name="open_at"
          type="datetime-local"
          value={draft.scormOpenAt}
          onChange={(event) => onChange({ scormOpenAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['open_at']}
        />
        <Input
          label={t('activity.scorm.closeAtLabel')}
          name="close_at"
          type="datetime-local"
          value={draft.scormCloseAt}
          onChange={(event) => onChange({ scormCloseAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['close_at']}
        />
      </div>
    </fieldset>
  )
}
