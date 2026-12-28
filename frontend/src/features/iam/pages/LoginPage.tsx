import { useState } from 'react'
import type { FormEvent } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router'
import { ApiError, isRecord } from '../../../api/types.ts'
import { Button, buttonClassName, cn, Input } from '../../../components/ui/index.ts'
import {
  loginWithCredentials,
  loginWithLdap,
  passwordChangeRedirect,
  useAuthStore,
} from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { AuthPageLayout } from '../components/AuthPageLayout.tsx'
import { ResendVerification } from '../components/ResendVerification.tsx'
import { SsoSignInButtons } from '../oauth/GoogleSignIn.tsx'
import {
  canRegisterWithExternalProvider,
  hasAnyRedirectProvider,
  isGoogleCancelled,
  ldapErrorKey,
} from '../oauth/oauthLogic.ts'
import { useAuthConfigQuery } from '../registration/hooks.ts'
import { canUsePasswordReset } from '../registration/passwordResetLogic.ts'
import {
  canRegister,
  isAwaitingStep,
  isEmailAddress,
  sessionNoticeKey,
  signInRefusalKey,
} from '../registration/registrationLogic.ts'
import { extractProblemError } from '../utils/formatters.ts'
import { FORGOT_PASSWORD_ROUTE, REGISTER_ROUTE } from '../utils/routes.ts'

type SignInMode = 'local' | 'ldap'

function resolveRedirectTarget(state: unknown): string {
  if (!isRecord(state)) {
    return '/dashboard'
  }
  const from = state['from']
  if (!isRecord(from)) {
    return '/dashboard'
  }
  const pathname = from['pathname']
  if (typeof pathname !== 'string' || !pathname.startsWith('/') || pathname.startsWith('//')) {
    return '/dashboard'
  }
  if (pathname === '/login' || pathname === '/') {
    return '/dashboard'
  }
  const search = typeof from['search'] === 'string' ? from['search'] : ''
  const hash = typeof from['hash'] === 'string' ? from['hash'] : ''
  return `${pathname}${search}${hash}`
}

export function LoginPage() {
  const navigate = useNavigate()
  const location = useLocation()
  const { t } = useI18n()

  const status = useAuthStore((state) => state.status)
  const sessionNotice = useAuthStore((state) => state.sessionNotice)
  const clearSessionNotice = useAuthStore((state) => state.clearSessionNotice)

  const [mode, setMode] = useState<SignInMode>('local')
  const [login, setLogin] = useState('')
  const [password, setPassword] = useState('')
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const [errorCode, setErrorCode] = useState('')
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})
  // The login that was refused for an unverified email, as typed.
  const [unverifiedLogin, setUnverifiedLogin] = useState<string | null>(null)
  const [showsCancelled, setShowsCancelled] = useState(() => isGoogleCancelled(location.state))

  const authConfig = useAuthConfigQuery().data
  const ldapEnabled = authConfig?.ldap_enabled === true
  const effectiveMode: SignInMode = ldapEnabled ? mode : 'local'
  const canCreateAccount =
    authConfig !== undefined &&
    (canRegister(authConfig) || canRegisterWithExternalProvider(authConfig))

  const redirectTarget = resolveRedirectTarget(location.state)
  const noticeKey = sessionNotice !== null ? sessionNoticeKey(sessionNotice) : undefined
  const noticeText = noticeKey !== undefined ? t(noticeKey) : sessionNotice

  if (status === 'booting') {
    return (
      <div className="flex min-h-screen items-center justify-center bg-bg px-6 text-foreground">
        <p className="text-sm text-text-muted">{t('common.restoringSession')}</p>
      </div>
    )
  }

  if (status === 'authenticated') {
    return <Navigate to={redirectTarget} replace />
  }

  const switchMode = (next: SignInMode): void => {
    setMode(next)
    setErrorMessage(null)
    setErrorCode('')
    setFieldErrors({})
    setUnverifiedLogin(null)
  }

  const handleSubmit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setErrorMessage(null)
    setFieldErrors({})
    setUnverifiedLogin(null)
    setShowsCancelled(false)
    clearSessionNotice()
    setIsSubmitting(true)

    try {
      const me =
        effectiveMode === 'ldap'
          ? await loginWithLdap({ username: login.trim(), password })
          : await loginWithCredentials({ login: login.trim(), password })
      const destination =
        passwordChangeRedirect(me.force_password_change, redirectTarget) ?? redirectTarget
      void navigate(destination, { replace: true })
    } catch (error: unknown) {
      const code = error instanceof ApiError ? error.code : ''
      const refusal =
        effectiveMode === 'ldap' ? ldapErrorKey(code) : signInRefusalKey(code)
      const parsed = extractProblemError(error, t('auth.signInFailed'))
      setErrorMessage(refusal !== undefined ? t(refusal) : parsed.message)
      setErrorCode(code)
      setFieldErrors(parsed.details)
      if (effectiveMode === 'local' && code === 'email_not_verified') {
        setUnverifiedLogin(login.trim())
      }
    } finally {
      setIsSubmitting(false)
    }
  }

  // Also after a session ended for that reason; then the address is not known.
  const needsVerification =
    effectiveMode === 'local' &&
    (unverifiedLogin !== null || sessionNotice === 'email_not_verified')
  const knownEmail =
    unverifiedLogin !== null && isEmailAddress(unverifiedLogin) ? unverifiedLogin : undefined

  return (
    <AuthPageLayout title={t('auth.signInTitle')} description={t('auth.signInSubtitle')}>
      <div className="space-y-4">
        {ldapEnabled && (
          <div
            role="tablist"
            aria-label={t('auth.signInMethodAria')}
            className="grid grid-cols-2 rounded-sm border border-border bg-bg p-0.5"
          >
            {(
              [
                { id: 'local' as const, label: t('auth.localAccountTab') },
                {
                  id: 'ldap' as const,
                  label: authConfig.ldap_display_name || t('userForm.authLdap'),
                },
              ] as const
            ).map((item) => {
              const selected = effectiveMode === item.id
              return (
                <button
                  key={item.id}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  onClick={() => switchMode(item.id)}
                  className={cn(
                    'cursor-pointer truncate rounded-sm px-2.5 py-1.5 text-xs font-medium transition-colors',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                    selected
                      ? 'bg-primary text-primary-foreground'
                      : 'text-text-muted hover:text-foreground',
                  )}
                >
                  {item.label}
                </button>
              )
            })}
          </div>
        )}

        {sessionNotice !== null && (
          <div
            role="status"
            aria-live="polite"
            className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground"
          >
            {noticeText}
          </div>
        )}

        {showsCancelled && (
          <p
            role="status"
            className="rounded-sm border border-border bg-surface-muted px-3.5 py-2.5 text-sm text-foreground"
          >
            {t('oauth.cancelled')}
          </p>
        )}

        {errorMessage !== null && (
          <div
            role="alert"
            className={cn(
              'rounded-sm border px-3.5 py-2.5 text-sm',
              isAwaitingStep(errorCode)
                ? 'border-warning bg-warning-soft text-warning-foreground'
                : 'border-danger bg-danger-soft text-danger-foreground',
            )}
          >
            {errorMessage}
          </div>
        )}

        {needsVerification && (
          <div className="border-b border-border pb-5">
            <ResendVerification key={unverifiedLogin} email={knownEmail} />
          </div>
        )}

        <form
          onSubmit={(event) => {
            void handleSubmit(event)
          }}
          className="space-y-4"
          noValidate
        >
          <Input
            label={
              effectiveMode === 'ldap' ? t('auth.ldapUsernameLabel') : t('auth.emailOrUsername')
            }
            name={effectiveMode === 'ldap' ? 'username' : 'login'}
            type="text"
            value={login}
            onChange={(event) => setLogin(event.target.value)}
            placeholder={
              effectiveMode === 'ldap'
                ? t('auth.ldapUsernamePlaceholder')
                : t('auth.emailPlaceholder')
            }
            error={fieldErrors[effectiveMode === 'ldap' ? 'username' : 'login']}
            spellCheck={false}
            required
            autoComplete="username"
            autoFocus
          />

          <div className="space-y-1.5">
            <Input
              label={t('auth.password')}
              name="password"
              type="password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              placeholder={t('auth.passwordPlaceholder')}
              error={fieldErrors['password']}
              required
              autoComplete="current-password"
            />
            {effectiveMode === 'local' && canUsePasswordReset(authConfig) && (
              <div className="flex justify-end">
                <Link
                  to={FORGOT_PASSWORD_ROUTE}
                  className="rounded-sm text-xs font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                >
                  {t('auth.forgotPasswordLink')}
                </Link>
              </div>
            )}
          </div>

          <div className="pt-2">
            <Button
              type="submit"
              variant="primary"
              loading={isSubmitting}
              disabled={login.trim().length === 0 || password.length === 0}
              className="w-full"
            >
              {isSubmitting ? t('auth.signingIn') : t('auth.signInAction')}
            </Button>
          </div>
        </form>

        {hasAnyRedirectProvider(authConfig) && <SsoSignInButtons config={authConfig} divided />}

        {canCreateAccount && (
          <div className="space-y-2.5 border-t border-border pt-5 text-center">
            <p className="text-sm text-text-muted">{t('auth.noAccount')}</p>
            <Link to={REGISTER_ROUTE} className={buttonClassName('secondary', 'md', 'w-full')}>
              {t('auth.registerLink')}
            </Link>
          </div>
        )}
      </div>
    </AuthPageLayout>
  )
}
