import { useEffect, useId, useState } from 'react'
import { cn } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../../core/i18n/index.ts'
import { formatCountdown, spokenCountdown } from '../../utils/format.ts'

const WARM_BELOW_MS = 5 * 60_000
const TICK_MS = 250

/** Thresholds read out once to screen readers; the digits themselves stay silent. */
function milestoneKey(remainingMs: number): TranslationKey | null {
  if (remainingMs <= 0) {
    return 'exam.timer.milestoneExpired'
  }
  if (remainingMs <= 60_000) {
    return 'exam.timer.milestone1m'
  }
  if (remainingMs <= WARM_BELOW_MS) {
    return 'exam.timer.milestone5m'
  }
  if (remainingMs <= 15 * 60_000) {
    return 'exam.timer.milestone15m'
  }
  return null
}

export interface ExamTimerProps {
  /** The authoritative deadline in server epoch milliseconds; null for no limit. */
  readonly deadlineMs: number | null
  /** The server's current time. */
  readonly serverNow: () => number
}

/**
 * The countdown, on the server's clock. Only this component re-renders as time
 * passes, and only when the shown second changes.
 */
export function ExamTimer({ deadlineMs, serverNow }: ExamTimerProps) {
  const { t, locale } = useI18n()
  const labelId = useId()
  const remainingOf = () =>
    deadlineMs === null ? 0 : Math.max(0, Math.ceil((deadlineMs - serverNow()) / 1000)) * 1000
  const [remaining, setRemaining] = useState(remainingOf)
  const [tracked, setTracked] = useState(deadlineMs)

  // A new deadline from timer.sync shows at once, not on the next tick.
  if (tracked !== deadlineMs) {
    setTracked(deadlineMs)
    setRemaining(remainingOf())
  }

  useEffect(() => {
    if (deadlineMs === null) {
      return
    }
    const timer = window.setInterval(() => {
      setRemaining(Math.max(0, Math.ceil((deadlineMs - serverNow()) / 1000)) * 1000)
    }, TICK_MS)
    return () => window.clearInterval(timer)
  }, [deadlineMs, serverNow])

  if (deadlineMs === null) {
    return (
      <div className="shrink-0 text-end">
        <p className="text-xs text-text-muted">{t('exam.timer.timeLabel')}</p>
        <p className="text-sm text-foreground">{t('exam.timer.unlimited')}</p>
      </div>
    )
  }

  const warm = remaining < WARM_BELOW_MS
  const activeMilestone = milestoneKey(remaining)
  return (
    <div className="shrink-0 text-end">
      <p id={labelId} className={cn('text-xs', warm ? 'text-accent-foreground' : 'text-text-muted')}>
        {t('exam.timer.remainingLabel')}
      </p>
      <p
        role="timer"
        aria-labelledby={labelId}
        aria-describedby={`${labelId}-spoken`}
        data-remaining-ms={remaining}
        className={cn(
          'font-mono text-xl leading-tight font-medium tabular-nums sm:text-2xl',
          warm ? 'text-accent-foreground' : 'text-foreground',
        )}
      >
        {formatCountdown(remaining)}
      </p>
      <span id={`${labelId}-spoken`} className="sr-only">
        {spokenCountdown(remaining, locale)}
      </span>
      <span aria-live="polite" className="sr-only">
        {activeMilestone !== null ? t(activeMilestone) : null}
      </span>
    </div>
  )
}
