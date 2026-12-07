import { cn } from './cn.ts'

export type StatusTone = 'success' | 'warning' | 'danger' | 'neutral'
export type StatusVariant = 'quiet' | 'badge'

export interface StatusIndicatorProps {
  readonly label: string
  readonly tone?: StatusTone
  readonly variant?: StatusVariant
  readonly className?: string
}

const DOT_CLASSES: Readonly<Record<StatusTone, string>> = {
  success: 'bg-success',
  warning: 'bg-warning',
  danger: 'bg-danger',
  neutral: 'bg-text-muted',
}

const QUIET_TEXT_CLASSES: Readonly<Record<StatusTone, string>> = {
  success: 'text-foreground',
  warning: 'text-warning-foreground',
  danger: 'text-danger',
  neutral: 'text-text-muted',
}

const BADGE_CLASSES: Readonly<Record<StatusTone, string>> = {
  success: 'border-success bg-success-soft text-success-foreground',
  warning: 'border-warning bg-warning-soft text-warning-foreground',
  danger: 'border-danger bg-danger-soft text-danger-foreground',
  neutral: 'border-border bg-surface-muted text-text-muted',
}

export function StatusIndicator({
  label,
  tone = 'neutral',
  variant = 'quiet',
  className,
}: StatusIndicatorProps) {
  if (variant === 'badge') {
    return (
      <span
        className={cn(
          'inline-flex items-center gap-1.5 rounded-sm border px-2 py-0.5 text-xs font-medium',
          BADGE_CLASSES[tone],
          className,
        )}
      >
        <span aria-hidden="true" className={cn('h-1.5 w-1.5 shrink-0 rounded-full', DOT_CLASSES[tone])} />
        <span>{label}</span>
      </span>
    )
  }

  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 text-xs font-medium',
        QUIET_TEXT_CLASSES[tone],
        className,
      )}
    >
      <span aria-hidden="true" className={cn('h-1.5 w-1.5 shrink-0 rounded-full', DOT_CLASSES[tone])} />
      <span>{label}</span>
    </span>
  )
}
