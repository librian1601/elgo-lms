import type { ReactNode } from 'react'

export interface WidgetHeaderProps {
  readonly title: string
  readonly subtitle?: string
  /** Beside the heading, such as a filter or a link to all items. */
  readonly actions?: ReactNode
}

/** The heading of a widget. Without a title and a subtitle there is none. */
export function WidgetHeader({ title, subtitle = '', actions }: WidgetHeaderProps) {
  if (title === '' && subtitle === '' && actions === undefined) {
    return null
  }
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div className="max-w-xl min-w-0 space-y-1.5">
        {title !== '' && (
          <h2 className="font-display text-2xl font-medium tracking-tight wrap-anywhere text-foreground @2xl:text-3xl">
            {title}
          </h2>
        )}
        {subtitle !== '' && (
          <p className="text-sm leading-relaxed whitespace-pre-line wrap-anywhere text-text-muted @2xl:text-base">
            {subtitle}
          </p>
        )}
      </div>
      {actions}
    </div>
  )
}
