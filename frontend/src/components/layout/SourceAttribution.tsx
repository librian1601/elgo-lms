import { useI18n } from '../../core/i18n/index.ts'
import { cn } from '../ui/index.ts'

const ELGO_LMS_SOURCE_URL = 'https://github.com/librian1601/elgo-lms'

export interface SourceAttributionProps {
  readonly className?: string
}

/**
 * Quiet external link to the elgo-lms source repository, supporting AGPL-3.0
 * Section 13 network-service source notice without competing with institution branding.
 */
export function SourceAttribution({ className }: SourceAttributionProps) {
  const { t } = useI18n()

  return (
    <a
      href={ELGO_LMS_SOURCE_URL}
      target="_blank"
      rel="noopener noreferrer"
      aria-label={t('common.sourceCodeLinkAria')}
      className={cn(
        'inline-flex items-center gap-1 text-text-muted transition-colors hover:text-foreground focus-visible:rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
        className,
      )}
    >
      <span>{t('common.poweredByPrefix')}</span>
      <span translate="no" className="font-medium">
        elgo-lms
      </span>
      <span aria-hidden="true">·</span>
      <span translate="no">AGPL-3.0</span>
    </a>
  )
}
