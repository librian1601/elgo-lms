import { X } from 'lucide-react'
import { useEffect, useId, useRef } from 'react'
import type { ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useI18n } from '../../core/i18n/index.ts'
import { Button } from './Button.tsx'
import { cn } from './cn.ts'

export type DialogSize = 'sm' | 'md' | 'lg'

export interface DialogProps {
  readonly open: boolean
  readonly onClose: () => void
  readonly title: string
  readonly description?: string
  readonly closeLabel?: string
  readonly size?: DialogSize
  readonly preventClose?: boolean
  /** Off for long forms, where a stray click must not discard the writing. */
  readonly closeOnBackdrop?: boolean
  readonly footer?: ReactNode
  readonly children: ReactNode
}

const SIZE_CLASSES: Readonly<Record<DialogSize, string>> = {
  sm: 'max-w-md',
  md: 'max-w-lg',
  lg: 'max-w-2xl',
}

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  'iframe',
  'audio[controls]',
  'video[controls]',
  '[contenteditable]:not([contenteditable="false"])',
  '[tabindex]:not([tabindex="-1"])',
].join(',')

/** The controls Tab can reach inside the panel, in tab order of the document. */
function tabbableIn(panel: HTMLElement): HTMLElement[] {
  return Array.from(panel.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter(
    (element) => element.tabIndex >= 0 && element.getClientRects().length > 0,
  )
}

/** Only the dialog opened last traps the focus, should dialogs ever stack. */
function isTopmostDialog(panel: HTMLElement): boolean {
  const dialogs = document.querySelectorAll('[role="dialog"][aria-modal="true"]')
  return dialogs.item(dialogs.length - 1) === panel
}

export function Dialog({
  open,
  onClose,
  title,
  description,
  closeLabel,
  size = 'md',
  preventClose = false,
  closeOnBackdrop = true,
  footer,
  children,
}: DialogProps) {
  const { t } = useI18n()
  const titleId = useId()
  const descriptionId = useId()
  const panelRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) {
      return
    }

    const panel = panelRef.current
    // The control that opened the dialog gets the focus back when it closes,
    // so that keyboard users continue where they were.
    const active = document.activeElement
    const opener =
      active instanceof HTMLElement && active !== document.body && !panel?.contains(active)
        ? active
        : null
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    panel?.focus()

    return () => {
      document.body.style.overflow = previousOverflow
      if (opener?.isConnected === true) {
        opener.focus({ preventScroll: true })
      }
    }
  }, [open])

  useEffect(() => {
    if (!open) {
      return
    }

    // Tab and Shift+Tab cycle through the controls of the dialog and never
    // reach the page behind it.
    const trapTab = (event: KeyboardEvent): void => {
      const panel = panelRef.current
      if (panel === null || !isTopmostDialog(panel)) {
        return
      }
      const tabbable = tabbableIn(panel)
      const first = tabbable.at(0)
      const last = tabbable.at(-1)
      const active = document.activeElement
      if (first === undefined || last === undefined) {
        event.preventDefault()
        panel.focus()
        return
      }
      const outside = !(active instanceof Node) || !panel.contains(active)
      if (event.shiftKey && (outside || active === first || active === panel)) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && (outside || active === last)) {
        event.preventDefault()
        first.focus()
      }
    }

    const handleKeyDown = (event: KeyboardEvent): void => {
      if (event.key === 'Tab') {
        trapTab(event)
        return
      }
      if (event.key === 'Escape' && !preventClose) {
        event.preventDefault()
        onClose()
      }
    }

    window.addEventListener('keydown', handleKeyDown)
    return () => {
      window.removeEventListener('keydown', handleKeyDown)
    }
  }, [open, onClose, preventClose])

  if (!open || typeof document === 'undefined') {
    return null
  }

  return createPortal(
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-overlay p-4"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget && closeOnBackdrop && !preventClose) {
          onClose()
        }
      }}
    >
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={description !== undefined ? descriptionId : undefined}
        tabIndex={-1}
        className={cn(
          'flex max-h-[90vh] w-full flex-col rounded-md border border-border bg-surface text-foreground shadow-md outline-none',
          SIZE_CLASSES[size],
        )}
      >
        <div className="flex items-start justify-between gap-4 border-b border-border px-6 py-4">
          <div className="space-y-1">
            <h2 id={titleId} className="font-display text-lg font-medium tracking-tight text-foreground">
              {title}
            </h2>
            {description !== undefined && (
              <p id={descriptionId} className="text-sm text-text-muted">
                {description}
              </p>
            )}
          </div>
          <Button
            variant="ghost"
            size="sm"
            onClick={onClose}
            disabled={preventClose}
            aria-label={closeLabel ?? t('common.closeDialog')}
            className="shrink-0 px-2"
          >
            <X className="h-4 w-4" aria-hidden="true" />
          </Button>
        </div>

        <div className="overflow-y-auto overscroll-contain px-6 py-5">{children}</div>

        {footer !== undefined && (
          <div className="flex items-center justify-end gap-2 border-t border-border px-6 py-3.5">
            {footer}
          </div>
        )}
      </div>
    </div>,
    document.body,
  )
}
