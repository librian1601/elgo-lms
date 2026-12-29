import { useI18n } from '../../core/i18n/index.ts'
import { cn } from '../ui/cn.ts'

export interface AcademicTermBadgeProps {
  /** 'pill' renders a bordered hero surface chip; 'inline' renders quiet metadata text. */
  readonly variant?: 'pill' | 'inline'
  readonly className?: string
}

/**
 * Displays the institution-wide dynamic academic term from GET /api/v1/site.
 * Returns null cleanly whenever visibility is off or the term name is empty.
 */
export function AcademicTermBadge({ variant = 'pill', className }: AcademicTermBadgeProps) {
  const { siteSettings, t } = useI18n()
  const term = siteSettings.academic_term
  const trimmedName = term.name.trim()

  if (!term.is_visible || trimmedName === '') {
    return null
  }

  if (variant === 'inline') {
    return (
      <span className={cn('inline-flex items-center gap-1.5', className)}>
        <span>{trimmedName}</span>
        {!term.is_active && (
          <span className="rounded-xs bg-surface-muted px-1.5 py-0.5 text-[11px] font-medium text-text-muted">
            {t('term.archiveIndicator')}
          </span>
        )}
      </span>
    )
  }

  return (
    <div
      className={cn(
        'inline-flex flex-wrap items-center gap-2 rounded-sm border border-border bg-surface px-3 py-1 text-xs font-medium text-text-muted shadow-sm',
        className,
      )}
    >
      <span
        aria-hidden="true"
        className={cn(
          'h-2 w-2 rounded-full',
          term.is_active ? 'bg-accent' : 'bg-border',
        )}
      />
      <span className="text-foreground">{trimmedName}</span>
      {!term.is_active && (
        <span className="rounded-xs bg-surface-muted px-1.5 py-0.5 text-[11px] text-text-muted">
          {t('term.archiveIndicator')}
        </span>
      )}
    </div>
  )
}
