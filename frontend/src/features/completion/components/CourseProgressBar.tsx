import { CheckCircle2 } from 'lucide-react'
import { useI18n } from '../../../core/i18n/index.ts'

export interface CourseProgressBarProps {
  readonly completedCount: number
  readonly trackedCount: number
  readonly progressPercent: number
}

/** Flat editorial progress strip for the top of the course workspace. */
export function CourseProgressBar({
  completedCount,
  trackedCount,
  progressPercent,
}: CourseProgressBarProps) {
  const { t, formatNumber } = useI18n()
  if (trackedCount <= 0) {
    return null
  }
  const clamped = Math.max(0, Math.min(100, Math.round(progressPercent)))
  const allDone = completedCount >= trackedCount

  return (
    <section
      aria-label={t('completion.progressAria')}
      className="space-y-2.5 rounded-md border border-border bg-surface px-5 py-4 shadow-card"
    >
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <div className="flex items-center gap-2">
          {allDone && <CheckCircle2 className="h-4 w-4 text-success" aria-hidden="true" />}
          <h2 className="text-sm font-semibold text-foreground">
            {t('completion.progressHeading')}
          </h2>
        </div>
        <p className="font-mono text-xs font-medium tabular-nums text-text-muted">
          {t('completion.progressSummary', {
            completed: formatNumber(completedCount),
            total: formatNumber(trackedCount),
            percent: formatNumber(clamped),
          })}
        </p>
      </div>

      <div
        role="progressbar"
        aria-label={t('completion.progressAria')}
        aria-valuenow={clamped}
        aria-valuemin={0}
        aria-valuemax={100}
        className="h-2 w-full overflow-hidden rounded-full bg-surface-muted"
      >
        <div
          className="h-full rounded-full bg-primary transition-[width] duration-300 motion-reduce:transition-none"
          style={{ width: `${clamped}%` }}
        />
      </div>

      {allDone && (
        <p className="text-xs font-medium text-success-foreground">
          {t('completion.progressAllDone')}
        </p>
      )}
    </section>
  )
}
