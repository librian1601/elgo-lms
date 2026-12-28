import { cn } from '../../components/ui/index.ts'
import { useI18n } from '../i18n/index.ts'
import { useEditMode } from './useEditMode.ts'

export interface EditModeToggleProps {
  /** Hides the visible text label below the `lg` breakpoint (retains aria-label). */
  readonly compactOnMobile?: boolean
  /** Stretches the switch into a full-width row (for mobile navigation drawer). */
  readonly fullWidth?: boolean
  readonly className?: string
}

export function EditModeToggle({
  compactOnMobile = false,
  fullWidth = false,
  className,
}: EditModeToggleProps) {
  const { t } = useI18n()
  const { canEditHere, effectiveEditMode, toggleEnabled } = useEditMode()

  if (!canEditHere) {
    return null
  }

  const label = t('editMode.label')

  return (
    <button
      type="button"
      role="switch"
      aria-checked={effectiveEditMode}
      aria-label={label}
      data-testid="edit-mode-toggle"
      onClick={toggleEnabled}
      className={cn(
        'inline-flex h-9 cursor-pointer items-center gap-2.5 rounded-sm border px-2.5 text-sm font-medium transition-colors',
        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
        fullWidth && 'w-full justify-between px-3',
        effectiveEditMode
          ? 'border-primary/40 bg-surface-muted text-foreground'
          : 'border-border bg-surface text-text-muted hover:bg-surface-muted hover:text-foreground',
        className,
      )}
    >
      <span className={cn('whitespace-nowrap', compactOnMobile && 'hidden lg:inline')}>
        {label}
      </span>
      <span
        aria-hidden="true"
        className={cn(
          'relative inline-flex h-5 w-8.5 shrink-0 items-center rounded-full border transition-colors duration-150 motion-reduce:transition-none',
          effectiveEditMode
            ? 'border-primary bg-primary'
            : 'border-border bg-surface-muted',
        )}
      >
        <span
          className={cn(
            'block h-3.5 w-3.5 rounded-full transition-transform duration-150 motion-reduce:transition-none',
            effectiveEditMode
              ? 'translate-x-4 bg-primary-foreground rtl:-translate-x-4'
              : 'translate-x-0.5 bg-text-muted rtl:-translate-x-0.5',
          )}
        />
      </span>
    </button>
  )
}
