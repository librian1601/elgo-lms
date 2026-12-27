import { useRef } from 'react'
import type { KeyboardEvent } from 'react'
import { cn } from '../../../components/ui/index.ts'

export interface ViewTab<T extends string> {
  readonly value: T
  readonly label: string
}

export interface ViewTabsProps<T extends string> {
  readonly label: string
  /** Prefix of the element ids: `<id>-tab-<value>` and `<id>-panel`. */
  readonly id: string
  readonly tabs: readonly ViewTab<T>[]
  readonly value: T
  readonly onChange: (value: T) => void
}

/** Switches the panel below it. Left and right arrows move between the tabs. */
export function ViewTabs<T extends string>({ label, id, tabs, value, onChange }: ViewTabsProps<T>) {
  const listRef = useRef<HTMLDivElement>(null)

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0
    if (step === 0) {
      return
    }
    event.preventDefault()
    const current = tabs.findIndex((tab) => tab.value === value)
    const index = (current + step + tabs.length) % tabs.length
    const next = tabs[index]
    if (next !== undefined) {
      onChange(next.value)
      listRef.current?.querySelectorAll<HTMLButtonElement>('[role="tab"]')[index]?.focus()
    }
  }

  return (
    <div
      ref={listRef}
      role="tablist"
      aria-label={label}
      onKeyDown={handleKeyDown}
      className="inline-flex max-w-full flex-wrap rounded-sm border border-border bg-surface p-0.5"
    >
      {tabs.map((tab) => {
        const selected = tab.value === value
        return (
          <button
            key={tab.value}
            id={`${id}-tab-${tab.value}`}
            type="button"
            role="tab"
            aria-selected={selected}
            aria-controls={`${id}-panel`}
            tabIndex={selected ? 0 : -1}
            onClick={() => onChange(tab.value)}
            className={cn(
              'cursor-pointer rounded-sm px-3 py-1.5 text-xs font-medium tabular-nums transition-colors',
              'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
              selected
                ? 'bg-primary text-primary-foreground'
                : 'text-text-muted hover:text-foreground',
            )}
          >
            {tab.label}
          </button>
        )
      })}
    </div>
  )
}
