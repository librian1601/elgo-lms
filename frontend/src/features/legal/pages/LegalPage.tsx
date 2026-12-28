import { ArrowLeft, CalendarClock } from 'lucide-react'
import { Link } from 'react-router'
import { Button, buttonClassName } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { usePublicLegalPageQuery } from '../hooks.ts'
import { resolveLegalPageCopy } from '../legalLogic.ts'
import { PRIVACY_ROUTE, TERMS_ROUTE } from '../routes.ts'
import type { LegalPageSlug } from '../types.ts'

export interface LegalPageProps {
  readonly slug: LegalPageSlug
}

/** Public legal document screen rendered inside AppShell at /privacy and /terms. */
export function LegalPage({ slug }: LegalPageProps) {
  const { t, locale, formatDate } = useI18n()
  const query = usePublicLegalPageQuery(slug)
  const otherSlug: LegalPageSlug = slug === 'privacy' ? 'terms' : 'privacy'
  const otherRoute = otherSlug === 'privacy' ? PRIVACY_ROUTE : TERMS_ROUTE
  const otherLabel = otherSlug === 'privacy' ? t('legal.privacyLabel') : t('legal.termsLabel')

  if (query.isPending) {
    return (
      <div role="status" aria-live="polite" className="mx-auto max-w-3xl space-y-5 py-4">
        <div className="h-8 w-64 animate-pulse rounded-sm bg-surface-muted" />
        <div className="h-4 w-44 animate-pulse rounded-sm bg-surface-muted" />
        <div className="h-72 animate-pulse rounded-md border border-border bg-surface shadow-card" />
        <p className="text-xs text-text-muted">{t('legal.loading')}</p>
      </div>
    )
  }

  if (query.isError) {
    return (
      <div className="mx-auto max-w-3xl space-y-4">
        <div
          role="alert"
          className="space-y-3 rounded-md border border-danger bg-danger-soft p-6 text-sm text-danger-foreground"
        >
          <p>{t('legal.loadError')}</p>
          <Button
            variant="secondary"
            size="sm"
            loading={query.isFetching}
            onClick={() => void query.refetch()}
          >
            {t('common.retry')}
          </Button>
        </div>
        <Link to="/" className={buttonClassName('ghost', 'sm', '-ms-2.5')}>
          <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('router.home')}</span>
        </Link>
      </div>
    )
  }

  const page = query.data
  const { title, contentHtml } = resolveLegalPageCopy(page, locale)

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Link to="/" className={buttonClassName('ghost', 'sm', '-ms-2.5')}>
          <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('router.home')}</span>
        </Link>
        <Link to={otherRoute} className={buttonClassName('secondary', 'sm')}>
          {otherLabel}
        </Link>
      </div>

      <article className="space-y-6 rounded-md border border-border bg-surface p-6 shadow-card sm:p-9">
        <header className="space-y-2 border-b border-border pb-5">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {title}
          </h1>
          <p className="inline-flex items-center gap-1.5 text-xs text-text-muted">
            <CalendarClock className="h-3.5 w-3.5" aria-hidden="true" />
            <span>
              {t('legal.lastUpdated', {
                date: formatDate(page.updated_at, {
                  day: 'numeric',
                  month: 'long',
                  year: 'numeric',
                }),
              })}
            </span>
          </p>
        </header>

        <SafeContent
          content={contentHtml}
          format="html"
          className="text-sm leading-relaxed text-foreground sm:text-base"
        />
      </article>
    </div>
  )
}
