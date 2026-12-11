import { Download } from 'lucide-react'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { resolveDownloadUrl } from '../api.ts'
import { formatBytes } from '../utils/format.ts'

export interface FileAttachmentProps {
  readonly fileName: string
  readonly fileSize?: number
  readonly mimeType?: string
  readonly downloadUrl?: string
}

/** A stored file: what it is, and the way to get it. */
export function FileAttachment({ fileName, fileSize, mimeType, downloadUrl }: FileAttachmentProps) {
  const { t, locale } = useI18n()

  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-border bg-surface px-4 py-3 shadow-card">
      <div className="min-w-0">
        <p translate="no" className="text-sm font-medium wrap-anywhere text-foreground">
          {fileName}
        </p>
        <p className="flex flex-wrap gap-x-3 text-xs text-text-muted">
          {fileSize !== undefined && (
            <span className="font-mono tabular-nums">{formatBytes(fileSize, locale)}</span>
          )}
          {mimeType !== undefined && <span className="wrap-anywhere">{mimeType}</span>}
        </p>
      </div>
      {downloadUrl !== undefined && (
        <a
          href={resolveDownloadUrl(downloadUrl)}
          aria-label={t('activity.file.downloadAria', { name: fileName })}
          className={buttonClassName('secondary')}
        >
          <Download className="h-4 w-4" aria-hidden="true" />
          <span>{t('activity.file.download')}</span>
        </a>
      )}
    </div>
  )
}
