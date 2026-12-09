import { LOCALE_DESCRIPTORS, useI18n } from '../../core/i18n/index.ts'
import { cn } from '../ui/cn.ts'

export interface LocaleSwitcherProps {
  readonly className?: string
}

export function LocaleSwitcher({ className }: LocaleSwitcherProps) {
  const { locale, siteSettings, canOverrideLocale, setLocale, t } = useI18n()

  if (!canOverrideLocale) {
    return null
  }

  return (
    <div
      role="group"
      aria-label={t('nav.languageSelector')}
      className={cn(
        'inline-flex items-center rounded-sm border border-border bg-surface-muted p-0.5',
        className,
      )}
    >
      {siteSettings.supported_locales.map((code) => {
        const descriptor = LOCALE_DESCRIPTORS[code]
        const active = locale === code
        return (
          <button
            key={code}
            type="button"
            aria-pressed={active}
            aria-label={descriptor.nativeName}
            title={descriptor.nativeName}
            onClick={() => setLocale(code)}
            className={cn(
              'inline-flex h-7 min-w-8 cursor-pointer items-center justify-center rounded-sm px-2 text-xs font-medium transition-colors',
              'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
              active
                ? 'bg-surface text-foreground shadow-sm'
                : 'text-text-muted hover:text-foreground',
            )}
          >
            <span translate="no">{descriptor.shortCode}</span>
          </button>
        )
      })}
    </div>
  )
}
