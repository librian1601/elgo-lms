import { ArrowLeft, LogOut } from 'lucide-react'
import { useState } from 'react'
import type { FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { BrandLogo } from '../../../components/layout/BrandLogo.tsx'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import {
  releaseUnsavedChangesGuard,
  useUnsavedChangesGuard,
} from '../../../components/layout/useUnsavedChangesGuard.ts'
import { Button, PasswordInput } from '../../../components/ui/index.ts'
import {
  adoptSession,
  logoutSession,
  useAuthStore,
  useMustChangePassword,
} from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import { changePasswordApi } from '../api.ts'
import { ACCOUNT_PROFILE_ROUTE } from '../utils/routes.ts'

/**
 * Changes the signed-in user's password: /account/change-password. A session
 * the server holds for a password change can open nothing else.
 */
export function ChangePasswordPage() {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const user = useAuthStore((state) => state.user)
  const forced = useMustChangePassword()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [pending, setPending] = useState(false)
  const [message, setMessage] = useState<string | null>(null)
  const [fields, setFields] = useState<Readonly<Record<string, string>>>(NO_FIELD_ERRORS)
  const guard = useUnsavedChangesGuard(current !== '' || next !== '' || confirm !== '')

  const signOut = () => {
    // Signing out is leaving on purpose: the typed passwords are not kept.
    releaseUnsavedChangesGuard()
    void logoutSession()
  }

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setMessage(null)
    if (next !== confirm) {
      setFields({ confirm_password: t('account.password.mismatch') })
      return
    }
    setFields(NO_FIELD_ERRORS)
    setPending(true)
    try {
      const session = await changePasswordApi({ current_password: current, new_password: next })
      // Every other session has ended; this one carries on with the new token.
      await adoptSession(session)
      releaseUnsavedChangesGuard()
      void navigate(forced ? '/dashboard' : ACCOUNT_PROFILE_ROUTE, { replace: true })
    } catch (cause: unknown) {
      const error = toFormError(cause, { 429: t('account.password.rateLimited') }, {}, locale)
      setMessage(error.message)
      setFields(error.fields)
      setPending(false)
    }
  }

  return (
    <div className="flex min-h-screen flex-col bg-bg text-foreground">
      <header className="flex items-center justify-between border-b border-border bg-surface px-6 py-3.5 shadow-sm">
        <BrandLogo compact />
        {forced ? (
          <Button variant="ghost" size="sm" onClick={signOut}>
            <LogOut className="h-3.5 w-3.5" aria-hidden="true" />
            {t('nav.signOut')}
          </Button>
        ) : (
          <Link
            to={ACCOUNT_PROFILE_ROUTE}
            className="inline-flex h-8 items-center gap-1.5 rounded-sm px-2.5 text-xs font-medium text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
            {t('account.password.back')}
          </Link>
        )}
      </header>

      <main className="flex flex-1 items-center justify-center px-6 py-12">
        <div className="w-full max-w-md rounded-md border border-border bg-surface p-8 shadow-card">
          <div className="space-y-1.5 border-b border-border pb-5">
            <h1 className="font-display text-2xl font-medium tracking-tight text-foreground">
              {forced ? t('account.password.requiredTitle') : t('account.password.title')}
            </h1>
            <p className="text-sm text-text-muted">
              {forced ? t('account.password.requiredBody') : t('account.password.description')}
            </p>
            {user !== null && (
              <p className="text-xs text-text-muted">
                {t('account.password.signedInAs', { name: user.full_name, username: user.username })}
              </p>
            )}
          </div>

          <form onSubmit={(event) => void submit(event)} className="mt-6 space-y-4" noValidate>
            {message !== null && (
              <div
                role="alert"
                className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
              >
                {message}
              </div>
            )}

            {/* For password managers: whose password this is. */}
            <input
              type="text"
              name="username"
              autoComplete="username"
              value={user?.username ?? ''}
              readOnly
              hidden
            />
            <PasswordInput
              label={t('account.password.current')}
              name="current_password"
              value={current}
              onChange={(event) => setCurrent(event.target.value)}
              showLabel={t('auth.showPassword')}
              hideLabel={t('auth.hidePassword')}
              error={fields['current_password']}
              required
              autoComplete="current-password"
              autoFocus
            />
            <PasswordInput
              label={t('account.password.new')}
              name="new_password"
              value={next}
              onChange={(event) => setNext(event.target.value)}
              showLabel={t('auth.showPassword')}
              hideLabel={t('auth.hidePassword')}
              hint={t('account.password.hint')}
              error={fields['new_password']}
              required
              autoComplete="new-password"
            />
            <PasswordInput
              label={t('account.password.confirm')}
              name="confirm_password"
              value={confirm}
              onChange={(event) => setConfirm(event.target.value)}
              showLabel={t('auth.showPassword')}
              hideLabel={t('auth.hidePassword')}
              error={fields['confirm_password']}
              required
              autoComplete="new-password"
            />

            <div className="pt-2">
              <Button
                type="submit"
                variant="primary"
                loading={pending}
                disabled={current === '' || next === '' || confirm === ''}
                className="w-full"
              >
                {pending ? t('common.saving') : t('account.password.submit')}
              </Button>
            </div>
          </form>
        </div>
      </main>

      <UnsavedChangesDialog open={guard.isConfirming} onStay={guard.stay} onDiscard={guard.discard} />
    </div>
  )
}
