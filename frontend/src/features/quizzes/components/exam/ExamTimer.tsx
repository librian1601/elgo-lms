import { useEffect, useId, useState } from 'react'
import { cn } from '../../../../components/ui/index.ts'
import { formatCountdown, spokenCountdown } from '../../utils/format.ts'

const WARM_BELOW_MS = 5 * 60_000
const TICK_MS = 250

/** Thresholds read out once to screen readers; the digits themselves stay silent. */
function milestone(remainingMs: number): string | null {
  if (remainingMs <= 0) {
    return 'Waktu ujian habis.'
  }
  if (remainingMs <= 60_000) {
    return 'Sisa waktu kurang dari 1 menit.'
  }
  if (remainingMs <= WARM_BELOW_MS) {
    return 'Sisa waktu kurang dari 5 menit.'
  }
  if (remainingMs <= 15 * 60_000) {
    return 'Sisa waktu kurang dari 15 menit.'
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
      <div className="shrink-0 text-right">
        <p className="text-xs text-text-muted">Waktu</p>
        <p className="text-sm text-foreground">Tanpa batas</p>
      </div>
    )
  }

  const warm = remaining < WARM_BELOW_MS
  return (
    <div className="shrink-0 text-right">
      <p id={labelId} className={cn('text-xs', warm ? 'text-accent-foreground' : 'text-text-muted')}>
        Sisa waktu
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
        {spokenCountdown(remaining)}
      </span>
      <span aria-live="polite" className="sr-only">
        {milestone(remaining)}
      </span>
    </div>
  )
}
