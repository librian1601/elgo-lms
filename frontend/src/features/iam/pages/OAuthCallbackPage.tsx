import { useEffect } from 'react'
import { Link, Navigate, useSearchParams } from 'react-router'
import { Button, buttonClassName } from '../../../components/ui/index.ts'
import {
  adoptCookieSession,
  passwordChangeRedirect,
  useAuthStore,
  useMustChangePassword,
} from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { AuthPageLayout } from '../components/AuthPageLayout.tsx'
import { GOOGLE_CANCELLED_STATE, oauthOutcome } from '../oauth/oauthLogic.ts'
import { LOGIN_ROUTE } from '../utils/routes.ts'

const DASHBOARD_ROUTE = '/dashboard'

function BackToSignIn() {
  const { t } = useI18n()
  return (
    <Link to={LOGIN_ROUTE} className={buttonClassName('primary', 'md', 'w-full')}>
      {t('auth.backToSignIn')}
    </Link>
  )
}

/** The server left only the refresh cookie: the session itself is fetched with it. */
function CompleteSignIn() {
  const { t } = useI18n()
  const status = useAuthStore((state) => state.status)
  const mustChangePassword = useMustChangePassword()

  useEffect(() => {
    void adoptCookieSession()
  }, [])

  if (status === 'authenticated') {
    const target = passwordChangeRedirect(mustChangePassword, DASHBOARD_ROUTE) ?? DASHBOARD_ROUTE
    return <Navigate to={target} replace />
  }

  if (status === 'unauthenticated') {
    return (
      <AuthPageLayout title={t('oauth.errorTitle')}>
        <div className="space-y-5">
          <p role="alert" className="text-sm text-foreground">
            {t('oauth.sessionFailed')}
          </p>
          <div className="space-y-2.5">
            {/* The session is restored once per page load, so trying again is loading again. */}
            <Button variant="primary" className="w-full" onClick={() => window.location.reload()}>
              {t('common.retry')}
            </Button>
            <Link to={LOGIN_ROUTE} className={buttonClassName('ghost', 'md', 'w-full')}>
              {t('auth.backToSignIn')}
            </Link>
          </div>
        </div>
      </AuthPageLayout>
    )
  }

  return (
    <AuthPageLayout title={t('oauth.title')}>
      <p role="status" className="text-sm text-text-muted">
        {t('oauth.completing')}
      </p>
    </AuthPageLayout>
  )
}

/** Where the server sends the browser back after Google: /auth/oauth/callback?status=… */
export function OAuthCallbackPage() {
  const { t } = useI18n()
  const [params] = useSearchParams()
  const outcome = oauthOutcome(params)

  switch (outcome.kind) {
    case 'success':
      return <CompleteSignIn />
    case 'cancelled':
      return <Navigate to={LOGIN_ROUTE} replace state={GOOGLE_CANCELLED_STATE} />
    case 'pending':
      return (
        <AuthPageLayout title={t('oauth.pendingTitle')}>
          <div className="space-y-5">
            <p role="status" className="text-sm text-foreground">
              {t('oauth.pendingBody')}
            </p>
            <BackToSignIn />
          </div>
        </AuthPageLayout>
      )
    case 'error':
      return (
        <AuthPageLayout title={t('oauth.errorTitle')}>
          <div className="space-y-5">
            <p role="alert" className="text-sm text-foreground">
              {t(outcome.messageKey)}
            </p>
            <BackToSignIn />
          </div>
        </AuthPageLayout>
      )
  }
}
