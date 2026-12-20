import { ArrowLeft, Moon, Sun } from 'lucide-react'
import { useState } from 'react'
import type { FormEvent } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router'
import { ApiError, isRecord } from '../../../api/types.ts'
import { BrandLogo } from '../../../components/layout/BrandLogo.tsx'
import { Button, Input } from '../../../components/ui/index.ts'
import { loginWithCredentials, useAuthStore } from '../../../core/auth/index.ts'
import type { SessionNoticeCode, SignInRefusalCode } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import { extractProblemError } from '../utils/formatters.ts'

/** Why the server refuses an account, in the reader's language. */
const REFUSAL_MESSAGES: Readonly<Record<SignInRefusalCode, TranslationKey>> = {
  account_suspended: 'auth.accountSuspended',
  login_disabled: 'auth.loginDisabled',
}

/** Known session notice codes translated in the active interface language. */
const SESSION_NOTICE_MESSAGES: Readonly<Record<SessionNoticeCode, TranslationKey>> = {
  session_expired: 'auth.sessionExpired',
  session_ended: 'auth.sessionEnded',
  password_changed: 'auth.passwordChanged',
  account_suspended: 'auth.accountSuspended',
  login_disabled: 'auth.loginDisabled',
}

function refusalMessage(code: string): TranslationKey | undefined {
  return Object.hasOwn(REFUSAL_MESSAGES, code)
    ? REFUSAL_MESSAGES[code as SignInRefusalCode]
    : undefined
}

function sessionNoticeMessage(notice: string): TranslationKey | undefined {
  return Object.hasOwn(SESSION_NOTICE_MESSAGES, notice)
    ? SESSION_NOTICE_MESSAGES[notice as SessionNoticeCode]
    : undefined
}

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
  const { mode, toggleMode, theme } = useTheme()
  const { t } = useI18n()

  const status = useAuthStore((state) => state.status)
  const sessionNotice = useAuthStore((state) => state.sessionNotice)
  const clearSessionNotice = useAuthStore((state) => state.clearSessionNotice)

  const [login, setLogin] = useState('')
  const [password, setPassword] = useState('')
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})

  const redirectTarget = resolveRedirectTarget(location.state)
  const noticeKey = sessionNotice !== null ? sessionNoticeMessage(sessionNotice) : undefined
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

  const handleSubmit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setErrorMessage(null)
    setFieldErrors({})
    clearSessionNotice()
    setIsSubmitting(true)

    try {
      await loginWithCredentials({ login: login.trim(), password })
      void navigate(redirectTarget, { replace: true })
    } catch (error: unknown) {
      const refusal = error instanceof ApiError ? refusalMessage(error.code) : undefined
      const parsed = extractProblemError(error, t('auth.signInFailed'))
      setErrorMessage(refusal !== undefined ? t(refusal) : parsed.message)
      setFieldErrors(parsed.details)
    } finally {
      setIsSubmitting(false)
    }
  }

  return (
    <div className="flex min-h-screen flex-col bg-bg text-foreground">
      <header className="flex items-center justify-between border-b border-border bg-surface/95 px-6 py-3.5 shadow-sm">
        <Link
          to="/"
          className="rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <BrandLogo compact subtitle={theme.institution_tagline?.trim() || undefined} />
        </Link>

        <div className="flex items-center gap-2">
          <Link
            to="/"
            className="inline-flex h-8 items-center gap-1.5 rounded-sm px-2.5 text-xs font-medium text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('auth.backToPortal')}</span>
          </Link>

          <Button
            variant="ghost"
            size="sm"
            onClick={toggleMode}
            aria-label={mode === 'dark' ? t('nav.switchToLight') : t('nav.switchToDark')}
          >
            {mode === 'dark' ? (
              <Sun className="h-4 w-4" aria-hidden="true" />
            ) : (
              <Moon className="h-4 w-4" aria-hidden="true" />
            )}
            <span className="hidden sm:inline">
              {mode === 'dark' ? t('nav.lightMode') : t('nav.darkMode')}
            </span>
          </Button>
        </div>
      </header>

      <main className="flex flex-1 items-center justify-center px-6 py-12">
        <div className="w-full max-w-sm rounded-md border border-border bg-surface p-8 shadow-card">
          <div className="space-y-1.5 border-b border-border pb-5">
            <h1 className="font-display text-2xl font-medium tracking-tight text-foreground">
              {t('auth.signInTitle')}
            </h1>
            <p className="text-sm text-text-muted">{t('auth.signInSubtitle')}</p>
          </div>

          <form
            onSubmit={(event) => {
              void handleSubmit(event)
            }}
            className="mt-6 space-y-4"
            noValidate
          >
            {sessionNotice !== null && (
              <div
                role="status"
                aria-live="polite"
                className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground"
              >
                {noticeText}
              </div>
            )}

            {errorMessage !== null && (
              <div
                role="alert"
                className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
              >
                {errorMessage}
              </div>
            )}

            <Input
              label={t('auth.emailOrUsername')}
              name="login"
              type="text"
              value={login}
              onChange={(event) => setLogin(event.target.value)}
              placeholder={t('auth.emailPlaceholder')}
              error={fieldErrors['login']}
              spellCheck={false}
              required
              autoComplete="username"
              autoFocus
            />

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
        </div>
      </main>
    </div>
  )
}
