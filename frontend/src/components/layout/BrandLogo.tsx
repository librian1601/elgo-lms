import { useState } from 'react'
import { useI18n } from '../../core/i18n/index.ts'
import { resolveThemeLogoUrl, useTheme } from '../../core/theme/index.ts'
import { cn } from '../ui/cn.ts'

export const DEFAULT_BRAND_ICON_SRC = '/favicon.png'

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
  const { t } = useI18n()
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
            alt={t('common.logoAlt', { name: displayName })}
            width={28}
            height={28}
            onError={() => setFailedSrc(resolvedLogoSrc)}
            className="h-7 w-7 object-contain"
          />
        </span>
      ) : (
        <span
          aria-hidden="true"
          className="inline-flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden"
        >
          <img
            src={DEFAULT_BRAND_ICON_SRC}
            alt=""
            width={32}
            height={32}
            className="h-8 w-8 object-contain"
          />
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
