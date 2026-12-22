import type { KeyboardEvent, ReactNode } from 'react'
import { Link } from 'react-router'
import { cn } from './cn.ts'

export interface LinkTab {
  readonly id: string
  readonly to: string
  readonly label: string
  /** Items that need attention, shown after the label when there are any. */
  readonly count?: { readonly text: string; readonly ariaLabel: string }
}

export interface LinkTabsProps {
  readonly ariaLabel: string
  readonly tabs: readonly LinkTab[]
  readonly activeId: string | undefined
  /** Extra links after the tabs, such as an ExtensionSlot. */
  readonly children?: ReactNode
}

/** Left/Right/Home/End move the focus across the tabs, besides Tab. */
function moveFocus(event: KeyboardEvent<HTMLElement>): void {
  const { key, currentTarget } = event
  if (key !== 'ArrowRight' && key !== 'ArrowLeft' && key !== 'Home' && key !== 'End') {
    return
  }
  const links = Array.from(currentTarget.querySelectorAll<HTMLAnchorElement>('a[href]'))
  const current = links.findIndex((link) => link === document.activeElement)
  if (current < 0) {
    return
  }
  event.preventDefault()
  if (key === 'Home' || key === 'End') {
    links.at(key === 'Home' ? 0 : -1)?.focus()
    return
  }
  const isRtl = getComputedStyle(currentTarget).direction === 'rtl'
  const step = (key === 'ArrowRight') === isRtl ? -1 : 1
  links[(current + step + links.length) % links.length]?.focus()
}

/** Underlined tabs that are links, for parts of a page with addresses of their own. */
export function LinkTabs({ ariaLabel, tabs, activeId, children }: LinkTabsProps) {
  return (
    <nav
      aria-label={ariaLabel}
      onKeyDown={moveFocus}
      className="flex gap-6 overflow-x-auto shadow-[inset_0_-1px_0_var(--color-border)]"
    >
      {tabs.map((tab) => (
        <Link
          key={tab.id}
          to={tab.to}
          aria-current={activeId === tab.id ? 'page' : undefined}
          className={cn(
            'shrink-0 border-b-2 py-2.5 text-sm font-medium transition-colors',
            'focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary',
            activeId === tab.id
              ? 'border-primary text-foreground'
              : 'border-transparent text-text-muted hover:text-foreground',
          )}
        >
          {tab.label}
          {tab.count !== undefined && (
            <span className="ms-2 inline-flex min-w-5 items-center justify-center rounded-sm bg-accent-soft px-1.5 text-xs leading-5 font-medium tabular-nums text-accent-foreground">
              <span aria-hidden="true">{tab.count.text}</span>
              <span className="sr-only">{tab.count.ariaLabel}</span>
            </span>
          )}
        </Link>
      ))}
      {children}
    </nav>
  )
}
