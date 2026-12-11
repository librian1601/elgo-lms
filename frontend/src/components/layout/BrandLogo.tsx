import { useState } from 'react'
import { resolveThemeLogoUrl, useTheme } from '../../core/theme/index.ts'
import { cn } from '../ui/cn.ts'

export interface BrandLogoProps {
  readonly subtitle?: string
  readonly compact?: boolean
  readonly className?: string
  /** Optional overrides for isolated live previews. */
  readonly institutionName?: string
  readonly logoUrl?: string | null
}

export function BrandLogo({
  subtitle,
  compact = false,
  className,
  institutionName,
  logoUrl,
}: BrandLogoProps) {
  const { theme } = useTheme()
  const [failedSrc, setFailedSrc] = useState<string | null>(null)

  const displayName = (institutionName ?? theme.institution_name).trim() || 'elgo-lms'
  const rawLogo = logoUrl !== undefined ? (logoUrl ?? '') : (theme.logo_url ?? '')
  const resolvedLogoSrc = resolveThemeLogoUrl(rawLogo)
  const showCustomLogo = resolvedLogoSrc !== null && failedSrc !== resolvedLogoSrc

  return (
    <span className={cn('inline-flex items-center gap-2.5', className)}>
      {showCustomLogo ? (
        <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-sm border border-border bg-surface p-0.5">
          <img
            src={resolvedLogoSrc}
            alt={`Logo ${displayName}`}
            width={28}
            height={28}
            onError={() => setFailedSrc(resolvedLogoSrc)}
            className="h-7 w-7 object-contain"
          />
        </span>
      ) : (
        <span
          aria-hidden="true"
          className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-sm bg-primary text-primary-foreground"
        >
          <svg viewBox="0 0 24 24" fill="none" className="h-4 w-4" focusable="false">
            <path
              d="M4.5 6.5c2.5-.8 5-.5 7.5 1 2.5-1.5 5-1.8 7.5-1v11.5c-2.5-.8-5-.5-7.5 1-2.5-1.5-5-1.8-7.5-1V6.5Z"
              stroke="currentColor"
              strokeWidth="1.7"
              strokeLinejoin="round"
            />
            <path d="M12 7.5v11.5" stroke="currentColor" strokeWidth="1.6" />
            <circle cx="16.5" cy="10.5" r="1.4" fill="var(--color-accent)" />
          </svg>
        </span>
      )}
      <span className="min-w-0 leading-tight">
        <span
          translate="no"
          className={cn(
            'block truncate font-display font-semibold tracking-tight text-foreground',
            compact ? 'text-base' : 'text-lg',
          )}
        >
          {displayName}
        </span>
        {subtitle !== undefined && subtitle.trim().length > 0 && (
          <span className="hidden truncate text-xs text-text-muted sm:block">{subtitle}</span>
        )}
      </span>
    </span>
  )
}
