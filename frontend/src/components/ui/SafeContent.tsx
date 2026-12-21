import { useEffect, useMemo, useRef } from 'react'
import { apiDownload } from '../../api/client.ts'
import { API_BASE_URL } from '../../api/types.ts'
import { useAuthStore } from '../../core/auth/index.ts'
import { useI18n } from '../../core/i18n/index.ts'
import { COURSE_MEDIA_SRC_REGEX } from '../editor/imageUpload.ts'
import { cn } from './cn.ts'
import { reloadSource, trackImage } from './mediaLoading.ts'
import type { ImageTracker } from './mediaLoading.ts'
import { markdownToSafeHtml, sanitizeHtml } from './safeHtml.ts'

export type ContentFormat = 'markdown' | 'html' | 'text'

export interface SafeContentProps {
  readonly content: string
  readonly format: ContentFormat
  readonly className?: string
}

/**
 * Renders content written by a user. `text` never becomes markup; `markdown`
 * and `html` are sanitized first.
 *
 * Inline course media images (`/api/v1/course-media/{uuid}.{png|jpg|webp}`)
 * are hydrated with the active Bearer token when signed in so images inside
 * draft, private, or hidden courses render cleanly without leaking tokens into
 * URLs.
 *
 * Every image shows a skeleton while it loads, and a reload button when it
 * fails, so a dropped connection does not need a reload of the whole page.
 *
 * Not exported from the barrel: import it directly, so that the parser and the
 * sanitizer load only with the screens that show content.
 */
export function SafeContent({ content, format, className }: SafeContentProps) {
  const { t } = useI18n()
  const containerRef = useRef<HTMLDivElement>(null)
  const accessToken = useAuthStore((state) => state.accessToken)
  const loadingLabel = t('content.image.loading')
  const failedLabel = t('content.image.failed')
  const retryLabel = t('content.image.retry')

  const html = useMemo(() => {
    if (format === 'text') {
      return null
    }
    return format === 'markdown' ? markdownToSafeHtml(content) : sanitizeHtml(content)
  }, [content, format])

  useEffect(() => {
    const container = containerRef.current
    if (container === null || html === null) {
      return
    }
    const images = Array.from(container.querySelectorAll<HTMLImageElement>('img'))
    if (images.length === 0) {
      return
    }
    const labels = { loading: loadingLabel, failed: failedLabel, retry: retryLabel }
    const controller = new AbortController()
    const createdUrls: string[] = []
    const trackers: ImageTracker[] = []

    /** Fetches course media with the session's token and shows it from a blob URL. */
    const hydrate = async (img: HTMLImageElement, src: string): Promise<void> => {
      const downloaded = await apiDownload(src, {
        accept: 'image/png,image/jpeg,image/webp,*/*',
        signal: controller.signal,
      })
      if (controller.signal.aborted) {
        return
      }
      const objectUrl = URL.createObjectURL(downloaded.blob)
      createdUrls.push(objectUrl)
      img.src = objectUrl
    }

    for (const img of images) {
      const rawSrc = img.dataset.courseMediaSrc ?? img.getAttribute('src') ?? ''
      const media = COURSE_MEDIA_SRC_REGEX.test(rawSrc)
      if (media) {
        img.dataset.courseMediaSrc = rawSrc
      }
      const authorized = media && accessToken !== null
      if (media && !authorized && API_BASE_URL !== '') {
        img.src = `${API_BASE_URL}${rawSrc}`
      }
      const tracker = trackImage(img, {
        labels,
        pending: authorized,
        reload: () => (authorized ? hydrate(img, rawSrc) : reloadSource(img)),
      })
      trackers.push(tracker)
      if (authorized) {
        hydrate(img, rawSrc).then(
          () => {
            if (!controller.signal.aborted) {
              tracker.settle('ready')
            }
          },
          () => {
            if (!controller.signal.aborted) {
              tracker.settle('failed')
            }
          },
        )
      }
    }

    return () => {
      controller.abort()
      for (const tracker of trackers) {
        tracker.destroy()
      }
      for (const url of createdUrls) {
        URL.revokeObjectURL(url)
      }
    }
  }, [html, accessToken, loadingLabel, failedLabel, retryLabel])

  if (html === null) {
    return (
      <div className={cn('max-w-prose wrap-anywhere whitespace-pre-wrap', className)}>{content}</div>
    )
  }

  return (
    <div
      ref={containerRef}
      className={cn('safe-content max-w-prose', className)}
      dangerouslySetInnerHTML={{ __html: html }}
    />
  )
}
