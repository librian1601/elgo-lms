import { FileInput, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { H5pPackage } from '../h5p/types.ts'
import type { ActivityDraft } from '../utils/draft.ts'
import { formatBytes, formatDateTime } from '../utils/format.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

export interface H5pFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly editing: boolean
  /** Largest package the course accepts. */
  readonly limitBytes: number
}

function CurrentPackage({ current }: { readonly current: H5pPackage }) {
  const { t, locale, formatNumber } = useI18n()
  const facts: readonly (readonly [string, string])[] = [
    [t('activity.h5p.factTitle'), current.title],
    [t('activity.h5p.factLibrary'), `${current.main_library} ${current.main_library_version}`],
    [t('activity.h5p.factFile'), `${current.filename} (${formatBytes(current.size, locale)})`],
    [
      t('activity.h5p.factContent'),
      t('activity.h5p.contentSummary', {
        files: formatNumber(current.file_count),
        size: formatBytes(current.total_extracted_bytes, locale),
      }),
    ],
    [t('activity.h5p.factUploaded'), formatDateTime(current.uploaded_at, locale)],
  ]

  return (
    <section
      aria-label={t('activity.h5p.currentPackage')}
      className="rounded-sm border border-border bg-surface-muted/50 p-4"
    >
      <h3 className="text-sm font-medium text-foreground">{t('activity.h5p.currentPackage')}</h3>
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

/** The package of an H5P activity with its time window. */
export function H5pFields({ draft, onChange, errors, editing, limitBytes }: H5pFieldsProps) {
  const { t, locale } = useI18n()
  const size = formatBytes(limitBytes, locale)

  return (
    <fieldset className="space-y-5">
      <legend className="sr-only">{t('activity.h5p.settingsLegend')}</legend>

      {draft.h5pPackage !== null && <CurrentPackage current={draft.h5pPackage} />}
      <FileInput
        label={editing ? t('activity.h5p.replaceLabel') : t('activity.h5p.fileLabel')}
        name="file"
        // Phones that do not know the extension only offer files of this type.
        accept=".h5p,application/octet-stream"
        hint={
          editing ? t('activity.h5p.replaceHint', { size }) : t('activity.h5p.fileHint', { size })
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
          label={t('activity.h5p.openAtLabel')}
          name="open_at"
          type="datetime-local"
          value={draft.h5pOpenAt}
          onChange={(event) => onChange({ h5pOpenAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['open_at']}
        />
        <Input
          label={t('activity.h5p.closeAtLabel')}
          name="close_at"
          type="datetime-local"
          value={draft.h5pCloseAt}
          onChange={(event) => onChange({ h5pCloseAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['close_at']}
        />
      </div>
    </fieldset>
  )
}
