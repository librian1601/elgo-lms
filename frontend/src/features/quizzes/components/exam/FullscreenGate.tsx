import { AlertTriangle, Maximize } from 'lucide-react'
import { useId } from 'react'
import type { ReactNode } from 'react'
import { Button } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'

export interface FullscreenOverlayProps {
  readonly onEnter: () => void
  /** The exam timer, so the time left stays in sight behind the cover. */
  readonly timer: ReactNode
}

/**
 * Covers a strict exam while the page is out of fullscreen. The questions stay
 * hidden (the page behind is inert); the timer and autosave keep running.
 */
export function FullscreenOverlay({ onEnter, timer }: FullscreenOverlayProps) {
  const { t } = useI18n()
  const titleId = useId()
  const bodyId = useId()
  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby={titleId}
      aria-describedby={bodyId}
      className="fixed inset-0 z-40 flex items-center justify-center bg-bg px-5 py-8"
    >
      <div className="w-full max-w-md space-y-5 rounded-md border border-border bg-surface p-6 text-center shadow-popover sm:p-8">
        <Maximize className="mx-auto h-6 w-6 text-primary" aria-hidden="true" />
        <div className="space-y-2">
          <h2 id={titleId} className="font-display text-2xl font-medium text-foreground">
            {t('exam.fullscreen.title')}
          </h2>
          <p id={bodyId} className="text-sm text-text-muted">
            {t('exam.fullscreen.body')}
          </p>
        </div>
        <div className="flex justify-center">{timer}</div>
        {/* Focused on mount, so Enter or Space brings the exam back at once. */}
        <Button variant="primary" className="w-full" autoFocus onClick={onEnter}>
          <Maximize className="h-4 w-4" aria-hidden="true" />
          <span>{t('exam.fullscreen.enter')}</span>
        </Button>
      </div>
    </div>
  )
}

/** A strict exam in a browser that cannot go fullscreen: a warning, never a lock. */
export function FullscreenUnsupportedNotice() {
  const { t } = useI18n()
  return (
    <p
      role="note"
      className="flex items-start gap-2.5 border-s-2 border-warning bg-warning-soft px-4 py-3 text-sm text-warning-foreground"
    >
      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
      <span>{t('exam.fullscreen.unsupported')}</span>
    </p>
  )
}
