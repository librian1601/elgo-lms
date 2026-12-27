import type { ReactNode } from 'react'
import { cn } from '../../../components/ui/index.ts'

export interface LessonNoticeProps {
  readonly tone: 'neutral' | 'success' | 'warning'
  readonly title?: string
  readonly children?: ReactNode
}

/** A short message about the state of a lesson or an answer. */
export function LessonNotice({ tone, title, children }: LessonNoticeProps) {
  return (
    <div
      role="status"
      className={cn(
        'space-y-1 rounded-sm border px-3.5 py-2.5 text-sm',
        tone === 'success' && 'border-success bg-success-soft text-success-foreground',
        tone === 'warning' && 'border-warning bg-warning-soft text-warning-foreground',
        tone === 'neutral' && 'border-border bg-surface-muted text-foreground',
      )}
    >
      {title !== undefined && <p className="font-medium">{title}</p>}
      {children}
    </div>
  )
}
