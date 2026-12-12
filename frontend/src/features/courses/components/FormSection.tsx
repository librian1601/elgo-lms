import { useId } from 'react'
import type { ReactNode } from 'react'
import { cn } from '../../../components/ui/index.ts'

export interface FormSectionProps {
  readonly title: string
  readonly description?: string
  /** Separates the group from the one above it with a hairline. */
  readonly divided?: boolean
  readonly children: ReactNode
}

/** A titled group of fields inside a form page's card. */
export function FormSection({ title, description, divided = false, children }: FormSectionProps) {
  const headingId = useId()

  return (
    <section
      aria-labelledby={headingId}
      className={cn('space-y-4', divided && 'border-t border-border pt-6')}
    >
      <div className="space-y-1">
        <h2 id={headingId} className="font-display text-lg font-medium text-foreground">
          {title}
        </h2>
        {description !== undefined && <p className="text-sm text-text-muted">{description}</p>}
      </div>
      {children}
    </section>
  )
}
