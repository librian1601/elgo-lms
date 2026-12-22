import type { ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { Button, buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { AuthPageLayout } from '../components/AuthPageLayout.tsx'
import { ResendVerification } from '../components/ResendVerification.tsx'
import { useVerifyEmailQuery } from '../registration/hooks.ts'
import { verificationFailure, verificationOutcome } from '../registration/registrationLogic.ts'
import type { VerificationOutcome } from '../registration/registrationLogic.ts'
import { LOGIN_ROUTE } from '../utils/routes.ts'

const OUTCOME_TEXT: Readonly<
  Record<VerificationOutcome, { readonly title: TranslationKey; readonly body: TranslationKey }>
> = {
  active: { title: 'verify.activeTitle', body: 'verify.activeBody' },
  pending: { title: 'verify.pendingTitle', body: 'verify.pendingBody' },
  rejected: { title: 'verify.rejectedTitle', body: 'auth.accountRejected' },
  invalid: { title: 'verify.invalidTitle', body: 'verify.invalidBody' },
  failed: { title: 'verify.failedTitle', body: 'verify.failedBody' },
}

function SignInLink({ label, primary = false }: { readonly label: string; readonly primary?: boolean }) {
  return (
    <Link
      to={LOGIN_ROUTE}
      className={buttonClassName(primary ? 'primary' : 'ghost', 'md', 'w-full')}
    >
      {label}
    </Link>
  )
}

/** Where the link of the verification email leads: /verify-email?token=… */
export function VerifyEmailPage() {
  const { t } = useI18n()
  const [params] = useSearchParams()
  const token = params.get('token')?.trim() ?? ''
  const verification = useVerifyEmailQuery(token)

  // Without a token this is simply where one asks for a link.
  if (token === '') {
    return (
      <AuthPageLayout title={t('verify.requestTitle')} description={t('verify.requestBody')}>
        <div className="space-y-3">
          <ResendVerification />
          <SignInLink label={t('auth.backToSignIn')} />
        </div>
      </AuthPageLayout>
    )
  }

  if (verification.isFetching || (verification.data === undefined && !verification.isError)) {
    return (
      <AuthPageLayout title={t('verify.title')}>
        <p role="status" className="text-sm text-text-muted">
          {t('verify.checking')}
        </p>
      </AuthPageLayout>
    )
  }

  const outcome =
    verification.data !== undefined
      ? verificationOutcome(verification.data)
      : verificationFailure(verification.error instanceof ApiError ? verification.error.code : null)
  const text = OUTCOME_TEXT[outcome]

  const actions: Readonly<Record<VerificationOutcome, ReactNode>> = {
    active: <SignInLink label={t('verify.signInNow')} primary />,
    pending: <SignInLink label={t('auth.backToSignIn')} />,
    rejected: <SignInLink label={t('auth.backToSignIn')} />,
    invalid: (
      <div className="space-y-3">
        <ResendVerification />
        <SignInLink label={t('auth.goToSignIn')} />
      </div>
    ),
    failed: (
      <Button variant="primary" className="w-full" onClick={() => void verification.refetch()}>
        {t('common.retry')}
      </Button>
    ),
  }

  return (
    <AuthPageLayout title={t(text.title)}>
      <div className="space-y-5">
        <p role="status" className="text-sm text-foreground">
          {t(text.body)}
        </p>
        {actions[outcome]}
      </div>
    </AuthPageLayout>
  )
}
