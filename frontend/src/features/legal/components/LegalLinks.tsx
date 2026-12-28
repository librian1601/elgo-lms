import { Link } from 'react-router'
import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { PRIVACY_ROUTE, TERMS_ROUTE } from '../routes.ts'

export interface LegalLinksProps {
  readonly className?: string
}

const LINK_CLASS =
  'rounded-sm text-text-muted transition-colors hover:text-foreground hover:underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'

/** Quiet navigation links to the public Privacy Policy and Terms of Service pages. */
export function LegalLinks({ className }: LegalLinksProps) {
  const { t } = useI18n()

  return (
    <nav
      aria-label={t('legal.linksAria')}
      className={cn('inline-flex flex-wrap items-center gap-x-2.5 gap-y-1', className)}
    >
      <Link to={PRIVACY_ROUTE} className={LINK_CLASS}>
        {t('legal.privacyLabel')}
      </Link>
      <span className="text-border" aria-hidden="true">
        ·
      </span>
      <Link to={TERMS_ROUTE} className={LINK_CLASS}>
        {t('legal.termsLabel')}
      </Link>
    </nav>
  )
}
