import { useEffect, useMemo, useRef } from 'react'
import { apiDownload } from '../../api/client.ts'
import { API_BASE_URL } from '../../api/types.ts'
import { useAuthStore } from '../../core/auth/index.ts'
import { COURSE_MEDIA_SRC_REGEX } from '../editor/imageUpload.ts'
import { cn } from './cn.ts'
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
 * Not exported from the barrel: import it directly, so that the parser and the
 * sanitizer load only with the screens that show content.
 */
export function SafeContent({ content, format, className }: SafeContentProps) {
  const containerRef = useRef<HTMLDivElement>(null)
  const accessToken = useAuthStore((state) => state.accessToken)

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
    const targets: { readonly img: HTMLImageElement; readonly src: string }[] = []
    for (const img of images) {
      const rawSrc = img.dataset.courseMediaSrc ?? img.getAttribute('src') ?? ''
      if (COURSE_MEDIA_SRC_REGEX.test(rawSrc)) {
        img.dataset.courseMediaSrc = rawSrc
        targets.push({ img, src: rawSrc })
      }
    }
    if (targets.length === 0) {
      return
    }

    if (accessToken === null) {
      if (API_BASE_URL !== '') {
        for (const { img, src } of targets) {
          img.src = `${API_BASE_URL}${src}`
        }
      }
      return
    }

    const controller = new AbortController()
    const createdUrls: string[] = []

    for (const { img, src } of targets) {
      void (async () => {
        try {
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
        } catch {
          // Keep the browser's default fallback if the image is unavailable.
        }
      })()
    }

    return () => {
      controller.abort()
      for (const url of createdUrls) {
        URL.revokeObjectURL(url)
      }
    }
  }, [html, accessToken])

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
