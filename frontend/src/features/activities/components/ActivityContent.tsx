import { ExternalLink } from 'lucide-react'
import { buttonClassName } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import type { ActivityDetail } from '../types.ts'
import { safeWebUrl } from '../utils/format.ts'
import { FileAttachment } from './FileAttachment.tsx'

/** The body of a page or resource. Assignments have their own view. */
export function ActivityContent({ activity }: { readonly activity: ActivityDetail }) {
  const { t } = useI18n()

  if (activity.text_media !== undefined) {
    return activity.text_media.content_html.trim() === '' ? (
      <p className="text-sm text-text-muted">{t('activity.textMedia.empty')}</p>
    ) : (
      <article className="rounded-md border border-border bg-surface p-6 shadow-card">
        <SafeContent content={activity.text_media.content_html} format="html" />
      </article>
    )
  }

  if (activity.page !== undefined) {
    return activity.page.body.trim() === '' ? (
      <p className="text-sm text-text-muted">{t('activity.content.emptyPage')}</p>
    ) : (
      <article className="rounded-md border border-border bg-surface p-6 shadow-card">
        <SafeContent content={activity.page.body} format={activity.page.content_format} />
      </article>
    )
  }

  const resource = activity.resource
  if (resource?.resource_type === 'file' && resource.file_name !== undefined) {
    return (
      <FileAttachment
        fileName={resource.file_name}
        fileSize={resource.file_size}
        mimeType={resource.mime_type}
        downloadUrl={activity.download_url}
      />
    )
  }

  const url = safeWebUrl(resource?.external_url)
  if (url !== null) {
    return (
      <div className="space-y-3 rounded-md border border-border bg-surface p-5 shadow-card">
        <p translate="no" className="max-w-prose font-mono text-xs break-all text-text-muted">
          {url.href}
        </p>
        <a
          href={url.href}
          target="_blank"
          rel="noopener noreferrer"
          className={buttonClassName('primary')}
        >
          <ExternalLink className="h-4 w-4" aria-hidden="true" />
          <span>{t('activity.content.openLink', { host: url.hostname })}</span>
        </a>
      </div>
    )
  }

  return <p className="text-sm text-text-muted">{t('activity.content.unavailable')}</p>
}
