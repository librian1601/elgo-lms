import { FileInput } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { ImscpPackage } from '../imscp/types.ts'
import type { ActivityDraft } from '../utils/draft.ts'
import { formatBytes, formatDateTime } from '../utils/format.ts'

export interface ImscpFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly editing: boolean
  /** Largest package the course accepts. */
  readonly limitBytes: number
}

function CurrentPackage({ current }: { readonly current: ImscpPackage }) {
  const { t, locale, formatNumber } = useI18n()
  const facts: readonly (readonly [string, string])[] = [
    [t('activity.imscp.factFile'), `${current.filename} (${formatBytes(current.size, locale)})`],
    [t('activity.imscp.factTitle'), current.manifest_title === '' ? '–' : current.manifest_title],
    [
      t('activity.imscp.factContent'),
      t('activity.imscp.contentSummary', {
        pages: formatNumber(current.page_count),
        files: formatNumber(current.file_count),
        size: formatBytes(current.total_extracted_bytes, locale),
      }),
    ],
    [t('activity.imscp.factUploaded'), formatDateTime(current.uploaded_at, locale)],
  ]

  return (
    <section
      aria-label={t('activity.imscp.currentPackage')}
      className="rounded-sm border border-border bg-surface-muted/50 p-4"
    >
      <h3 className="text-sm font-medium text-foreground">{t('activity.imscp.currentPackage')}</h3>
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

/** The package of an IMS Content Package activity: uploaded once, replaceable later. */
export function ImscpFields({ draft, onChange, errors, editing, limitBytes }: ImscpFieldsProps) {
  const { t, locale } = useI18n()
  const size = formatBytes(limitBytes, locale)

  return (
    <div className="space-y-4">
      {draft.imscpPackage !== null && <CurrentPackage current={draft.imscpPackage} />}
      <FileInput
        label={editing ? t('activity.imscp.replaceLabel') : t('activity.imscp.fileLabel')}
        name="file"
        accept=".zip,application/zip,application/x-zip-compressed"
        hint={
          editing ? t('activity.imscp.replaceHint', { size }) : t('activity.imscp.fileHint', { size })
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
    </div>
  )
}
