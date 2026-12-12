import { ChevronDown } from 'lucide-react'
import { useId, useState } from 'react'
import type { ReactNode } from 'react'
import { cn } from './cn.ts'

export interface DisclosureProps {
  readonly title: string
  readonly description?: string
  readonly defaultOpen?: boolean
  /** Opens the group when it becomes true, such as when a field inside has an error. */
  readonly forceOpen?: boolean
  /** Separates the group from the one above it with a hairline. */
  readonly divided?: boolean
  readonly children: ReactNode
}

/** A titled group of fields that the user can fold away. */
export function Disclosure({
  title,
  description,
  defaultOpen = false,
  forceOpen = false,
  divided = false,
  children,
}: DisclosureProps) {
  const contentId = useId()
  const [open, setOpen] = useState(defaultOpen || forceOpen)
  const [forced, setForced] = useState(forceOpen)
  if (forced !== forceOpen) {
    setForced(forceOpen)
    if (forceOpen) {
      setOpen(true)
    }
  }

  return (
    <section className={cn(divided && 'border-t border-border pt-5')}>
      <h2 className="font-display text-lg font-medium text-foreground">
        <button
          type="button"
          aria-expanded={open}
          aria-controls={contentId}
          onClick={() => setOpen((current) => !current)}
          className="flex w-full cursor-pointer items-center justify-between gap-3 rounded-sm text-start focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <span>{title}</span>
          <ChevronDown
            aria-hidden="true"
            className={cn(
              'h-4 w-4 shrink-0 text-text-muted transition-transform duration-150 motion-reduce:transition-none',
              open && 'rotate-180',
            )}
          />
        </button>
      </h2>
      {description !== undefined && <p className="mt-1 text-sm text-text-muted">{description}</p>}
      <div id={contentId} hidden={!open} className="mt-4 space-y-4">
        {children}
      </div>
    </section>
  )
}
