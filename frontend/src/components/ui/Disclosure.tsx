import { ChevronDown } from 'lucide-react'
import { useId, useState } from 'react'
import type { ReactNode } from 'react'
import { cn } from './cn.ts'

export interface DisclosureProps {
  readonly title: string
  readonly description?: string
  readonly defaultOpen?: boolean
  /** Controlled expanded state; omit to manage open/close internally. */
  readonly open?: boolean
  readonly onOpenChange?: (open: boolean) => void
  /** Opens the group when it becomes true, such as when a field inside has an error. */
  readonly forceOpen?: boolean
  /** Separates the group from the one above it with a hairline. */
  readonly divided?: boolean
  /** Renders a quiet inline help trigger suitable inside an existing section. */
  readonly compact?: boolean
  readonly children: ReactNode
}

/** A titled group of fields that the user can fold away. */
export function Disclosure({
  title,
  description,
  defaultOpen = false,
  open: controlledOpen,
  onOpenChange,
  forceOpen = false,
  divided = false,
  compact = false,
  children,
}: DisclosureProps) {
  const contentId = useId()
  const [uncontrolledOpen, setUncontrolledOpen] = useState(defaultOpen || forceOpen)
  const [forced, setForced] = useState(forceOpen)
  if (forced !== forceOpen) {
    setForced(forceOpen)
    if (forceOpen) {
      if (controlledOpen === undefined) {
        setUncontrolledOpen(true)
      } else if (!controlledOpen) {
        onOpenChange?.(true)
      }
    }
  }

  const isOpen = controlledOpen ?? uncontrolledOpen
  const toggle = () => {
    const next = !isOpen
    if (controlledOpen === undefined) {
      setUncontrolledOpen(next)
    }
    onOpenChange?.(next)
  }

  if (compact) {
    return (
      <div className={cn(divided && 'border-t border-border pt-3')}>
        <button
          type="button"
          aria-expanded={isOpen}
          aria-controls={contentId}
          onClick={toggle}
          className="inline-flex cursor-pointer items-center gap-1.5 rounded-sm text-xs font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <span>{title}</span>
          <ChevronDown
            aria-hidden="true"
            className={cn(
              'h-3.5 w-3.5 shrink-0 transition-transform duration-150 motion-reduce:transition-none',
              isOpen && 'rotate-180',
            )}
          />
        </button>
        <div
          id={contentId}
          hidden={!isOpen}
          className="mt-2.5 space-y-2.5 border-s-2 border-border ps-3.5 text-xs leading-relaxed text-text-muted"
        >
          {children}
        </div>
      </div>
    )
  }

  return (
    <section className={cn(divided && 'border-t border-border pt-5')}>
      <h2 className="font-display text-lg font-medium text-foreground">
        <button
          type="button"
          aria-expanded={isOpen}
          aria-controls={contentId}
          onClick={toggle}
          className="flex w-full cursor-pointer items-center justify-between gap-3 rounded-sm text-start focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <span>{title}</span>
          <ChevronDown
            aria-hidden="true"
            className={cn(
              'h-4 w-4 shrink-0 text-text-muted transition-transform duration-150 motion-reduce:transition-none',
              isOpen && 'rotate-180',
            )}
          />
        </button>
      </h2>
      {description !== undefined && <p className="mt-1 text-sm text-text-muted">{description}</p>}
      <div id={contentId} hidden={!isOpen} className="mt-4 space-y-4">
        {children}
      </div>
    </section>
  )
}
