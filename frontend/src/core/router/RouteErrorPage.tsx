import { isRouteErrorResponse, Link, useRouteError } from 'react-router'
import { Button, buttonClassName } from '../../components/ui/index.ts'
import { useI18n } from '../i18n/index.ts'

/**
 * Shown by the router when a screen fails to render or its code fails to
 * load, such as a page bundle replaced by a newer release.
 */
export function RouteErrorPage() {
  const { t } = useI18n()
  const error = useRouteError()
  const missing = isRouteErrorResponse(error) && error.status === 404

  return (
    <main className="flex min-h-svh items-center justify-center bg-bg px-6 py-12">
      <section
        role="alert"
        className="w-full max-w-lg space-y-5 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8"
      >
        <div className="space-y-2">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground">
            {missing ? t('formPage.notFoundTitle') : t('router.errorTitle')}
          </h1>
          <p className="text-sm leading-relaxed text-text-muted">
            {missing ? t('formPage.notFoundBody') : t('router.errorBody')}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          {!missing && (
            <Button variant="primary" onClick={() => window.location.reload()}>
              {t('router.reload')}
            </Button>
          )}
          <Link to="/" reloadDocument className={buttonClassName('secondary')}>
            {t('router.home')}
          </Link>
        </div>
      </section>
    </main>
  )
}
