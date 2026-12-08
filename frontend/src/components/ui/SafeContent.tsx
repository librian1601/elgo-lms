import { useMemo } from 'react'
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
 * Not exported from the barrel: import it directly, so that the parser and the
 * sanitizer load only with the screens that show content.
 */
export function SafeContent({ content, format, className }: SafeContentProps) {
  const html = useMemo(() => {
    if (format === 'text') {
      return null
    }
    return format === 'markdown' ? markdownToSafeHtml(content) : sanitizeHtml(content)
  }, [content, format])

  if (html === null) {
    return (
      <div className={cn('max-w-prose wrap-anywhere whitespace-pre-wrap', className)}>{content}</div>
    )
  }

  return (
    <div className={cn('safe-content max-w-prose', className)} dangerouslySetInnerHTML={{ __html: html }} />
  )
}
