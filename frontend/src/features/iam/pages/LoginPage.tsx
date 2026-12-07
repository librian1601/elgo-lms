import { useState } from 'react'
import type { FormEvent } from 'react'
import { Navigate, useLocation, useNavigate } from 'react-router'
import { isRecord } from '../../../api/types.ts'
import { Button, Input } from '../../../components/ui/index.ts'
import { loginWithCredentials, useAuthStore } from '../../../core/auth/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import { extractProblemError } from '../utils/formatters.ts'

function resolveRedirectTarget(state: unknown): string {
  if (!isRecord(state)) {
    return '/'
  }
  const from = state['from']
  if (!isRecord(from)) {
    return '/'
  }
  const pathname = from['pathname']
  if (typeof pathname !== 'string' || !pathname.startsWith('/') || pathname.startsWith('//')) {
    return '/'
  }
  if (pathname === '/login') {
    return '/'
  }
  const search = typeof from['search'] === 'string' ? from['search'] : ''
  const hash = typeof from['hash'] === 'string' ? from['hash'] : ''
  return `${pathname}${search}${hash}`
}

export function LoginPage() {
  const navigate = useNavigate()
  const location = useLocation()
  const { mode, toggleMode } = useTheme()

  const status = useAuthStore((state) => state.status)
  const sessionNotice = useAuthStore((state) => state.sessionNotice)
  const clearSessionNotice = useAuthStore((state) => state.clearSessionNotice)

  const [login, setLogin] = useState('')
  const [password, setPassword] = useState('')
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})

  const redirectTarget = resolveRedirectTarget(location.state)

  if (status === 'booting') {
    return (
      <div className="flex min-h-screen items-center justify-center bg-bg px-6 text-foreground">
        <p className="text-sm text-text-muted">Restoring session…</p>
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
      const parsed = extractProblemError(error, 'Unable to sign in. Please try again.')
      setErrorMessage(parsed.message)
      setFieldErrors(parsed.details)
    } finally {
      setIsSubmitting(false)
    }
  }

  return (
    <div className="flex min-h-screen flex-col bg-bg text-foreground">
      <header className="flex items-center justify-between px-6 py-4">
        <div className="flex items-center gap-2.5">
          <span
            aria-hidden="true"
            className="inline-flex h-7 w-7 items-center justify-center rounded-sm bg-primary font-mono text-xs font-medium text-primary-foreground"
          >
            EL
          </span>
          <span className="text-sm font-semibold tracking-tight text-foreground">elgo-lms</span>
        </div>

        <Button
          variant="ghost"
          size="sm"
          onClick={toggleMode}
          aria-label={`Switch to ${mode === 'dark' ? 'light' : 'dark'} theme`}
        >
          {mode === 'dark' ? 'Light mode' : 'Dark mode'}
        </Button>
      </header>

      <main className="flex flex-1 items-center justify-center px-6 py-12">
        <div className="w-full max-w-sm rounded-md border border-border bg-surface p-8">
          <div className="space-y-1.5 border-b border-border pb-5">
            <h1 className="text-xl font-semibold tracking-tight text-foreground">Sign in</h1>
            <p className="text-sm text-text-muted">
              Enter your institutional email or username to continue.
            </p>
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
                className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground"
              >
                {sessionNotice}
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
              label="Email or username"
              name="login"
              type="text"
              value={login}
              onChange={(event) => setLogin(event.target.value)}
              placeholder="admin@institution.edu"
              error={fieldErrors['login']}
              required
              autoComplete="username"
              autoFocus
            />

            <Input
              label="Password"
              name="password"
              type="password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              placeholder="Enter your password"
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
                {isSubmitting ? 'Signing in…' : 'Sign in'}
              </Button>
            </div>
          </form>
        </div>
      </main>
    </div>
  )
}
