import { ChevronDown } from 'lucide-react'
import { useEffect, useId, useRef, useState } from 'react'
import type { KeyboardEvent, ReactNode } from 'react'
import { buttonClassName } from './buttonStyles.ts'
import type { ButtonSize, ButtonVariant } from './buttonStyles.ts'
import { cn } from './cn.ts'

export interface DropdownMenuItem {
  readonly id: string
  readonly label: string
  readonly hint?: string
  readonly icon?: ReactNode
  readonly disabled?: boolean
  readonly onSelect: () => void
}

export interface DropdownMenuProps {
  /** The trigger's content; a chevron follows it. */
  readonly label: ReactNode
  /** Names a trigger that is only an icon: no chevron, and a narrower menu. */
  readonly iconLabel?: string
  readonly items: readonly DropdownMenuItem[]
  readonly variant?: ButtonVariant
  readonly size?: ButtonSize
  readonly disabled?: boolean
  readonly align?: 'start' | 'end'
  readonly className?: string
}

/**
 * A button that opens a short list of actions. Arrow keys, Home and End move
 * between them; Escape, Tab or a click outside closes it, and focus returns to
 * the button.
 */
export function DropdownMenu({
  label,
  iconLabel,
  items,
  variant = 'secondary',
  size = 'md',
  disabled = false,
  align = 'end',
  className,
}: DropdownMenuProps) {
  const menuId = useId()
  const [open, setOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)
  const itemRefs = useRef<(HTMLButtonElement | null)[]>([])

  const enabled = items.flatMap((item, index) => (item.disabled === true ? [] : [index]))

  const focusItem = (index: number | undefined) => {
    if (index !== undefined) {
      itemRefs.current[index]?.focus()
    }
  }

  const close = (refocus: boolean) => {
    setOpen(false)
    if (refocus) {
      triggerRef.current?.focus()
    }
  }

  useEffect(() => {
    if (!open) {
      return
    }
    const onPointerDown = (event: MouseEvent) => {
      if (event.target instanceof Node && rootRef.current?.contains(event.target) !== true) {
        setOpen(false)
      }
    }
    window.addEventListener('mousedown', onPointerDown)
    return () => window.removeEventListener('mousedown', onPointerDown)
  }, [open])

  // The first action takes focus once the menu is drawn, or the menu itself if
  // none can be chosen, so that Escape and Tab still close it.
  const openMenu = () => {
    setOpen(true)
    window.requestAnimationFrame(() =>
      enabled.length === 0 ? menuRef.current?.focus() : focusItem(enabled[0]),
    )
  }

  const onMenuKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const at = enabled.indexOf(itemRefs.current.findIndex((node) => node === document.activeElement))
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault()
        focusItem(enabled[(at + 1) % enabled.length])
        break
      case 'ArrowUp':
        event.preventDefault()
        focusItem(enabled[(at - 1 + enabled.length) % enabled.length])
        break
      case 'Home':
        event.preventDefault()
        focusItem(enabled[0])
        break
      case 'End':
        event.preventDefault()
        focusItem(enabled.at(-1))
        break
      case 'Escape':
        event.preventDefault()
        close(true)
        break
      case 'Tab':
        close(false)
        break
      default:
        break
    }
  }

  return (
    <div ref={rootRef} className={cn('relative inline-block', className)}>
      <button
        ref={triggerRef}
        type="button"
        disabled={disabled}
        aria-label={iconLabel}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => (open ? close(false) : openMenu())}
        onKeyDown={(event) => {
          if (event.key === 'ArrowDown' && !open) {
            event.preventDefault()
            openMenu()
          }
        }}
        className={buttonClassName(variant, size)}
      >
        {label}
        {iconLabel === undefined && (
          <ChevronDown
            className={cn(
              'h-3.5 w-3.5 transition-transform duration-150 motion-reduce:transition-none',
              open && 'rotate-180',
            )}
            aria-hidden="true"
          />
        )}
      </button>
      {open && (
        <div
          ref={menuRef}
          id={menuId}
          role="menu"
          tabIndex={-1}
          onKeyDown={onMenuKeyDown}
          className={cn(
            'absolute top-full z-40 mt-1.5 rounded-md border border-border bg-surface p-1.5 text-start shadow-popover outline-none',
            iconLabel === undefined ? 'w-72' : 'w-60',
            align === 'end' ? 'end-0' : 'start-0',
          )}
        >
          {items.map((item, index) => (
            <button
              key={item.id}
              ref={(node) => {
                itemRefs.current[index] = node
              }}
              type="button"
              role="menuitem"
              tabIndex={-1}
              disabled={item.disabled}
              onClick={() => {
                close(true)
                item.onSelect()
              }}
              className={cn(
                'flex w-full cursor-pointer items-start gap-2.5 rounded-sm px-2.5 py-2 text-start text-sm text-foreground transition-colors',
                'hover:bg-surface-muted focus-visible:bg-surface-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary',
                'disabled:cursor-not-allowed disabled:opacity-50',
              )}
            >
              {item.icon !== undefined && (
                <span className="mt-0.5 shrink-0 text-text-muted" aria-hidden="true">
                  {item.icon}
                </span>
              )}
              <span className="min-w-0">
                <span className="block font-medium">{item.label}</span>
                {item.hint !== undefined && (
                  <span className="block text-xs text-text-muted">{item.hint}</span>
                )}
              </span>
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
