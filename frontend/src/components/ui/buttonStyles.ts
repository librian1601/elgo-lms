import { cn } from './cn.ts'

export type ButtonVariant =
  | 'primary'
  | 'secondary'
  | 'ghost'
  | 'ghost-danger'
  | 'danger'
  /** A pressed toggle that asks for attention, such as a "ragu-ragu" mark. */
  | 'warning'
export type ButtonSize = 'sm' | 'md'

const VARIANT_CLASSES: Readonly<Record<ButtonVariant, string>> = {
  primary:
    'border border-primary bg-primary text-primary-foreground hover:border-primary-hover hover:bg-primary-hover',
  secondary: 'border border-border bg-surface text-foreground hover:bg-surface-muted',
  ghost:
    'border border-transparent bg-transparent text-text-muted hover:bg-surface-muted hover:text-foreground',
  'ghost-danger':
    'border border-transparent bg-transparent text-danger hover:bg-danger-soft hover:text-danger-foreground',
  danger: 'border border-danger bg-danger text-primary-foreground hover:opacity-90',
  warning:
    'border border-warning bg-warning-soft text-warning-foreground hover:border-warning-foreground',
}

const SIZE_CLASSES: Readonly<Record<ButtonSize, string>> = {
  sm: 'h-8 px-2.5 text-xs gap-1.5',
  md: 'h-9 px-3.5 text-sm gap-2',
}

/** Button appearance, also for links that should look like buttons. */
export function buttonClassName(
  variant: ButtonVariant = 'secondary',
  size: ButtonSize = 'md',
  className?: string,
): string {
  return cn(
    'inline-flex cursor-pointer items-center justify-center rounded-sm font-medium transition-colors',
    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
    'disabled:cursor-not-allowed disabled:opacity-50',
    VARIANT_CLASSES[variant],
    SIZE_CLASSES[size],
    className,
  )
}
