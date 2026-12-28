import { Info } from 'lucide-react'
import { useState } from 'react'
import type { FormEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Link, Navigate } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { Button, buttonClassName, Input, PasswordInput } from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import { AuthPageLayout } from '../components/AuthPageLayout.tsx'
import { ResendVerification } from '../components/ResendVerification.tsx'
import { SsoSignInButtons } from '../oauth/GoogleSignIn.tsx'
import { canRegisterWithExternalProvider, hasAnyRedirectProvider } from '../oauth/oauthLogic.ts'
import { authConfigKey, useAuthConfigQuery, useRegisterMutation } from '../registration/hooks.ts'
import {
  canRegister,
  EMPTY_REGISTRATION,
  registerRequest,
  registrationFailure,
  validateRegistration,
} from '../registration/registrationLogic.ts'
import type { RegistrationDraft } from '../registration/registrationLogic.ts'
import type { AuthConfig } from '../registration/types.ts'
import { LOGIN_ROUTE, VERIFY_EMAIL_ROUTE } from '../utils/routes.ts'

const FORM_ID = 'register-form'
const TEXT_LINK =
  'rounded-sm font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'

interface Registered {
  readonly email: string
  readonly requiresApproval: boolean
}

/** What holds for every new account, however it registers. */
function RegistrationNotes({ config }: { readonly config: AuthConfig }) {
  const { t } = useI18n()
  const domains = config.allowed_email_domains
  const notes = [
    ...(config.registration_mode === 'approval' ? [t('register.approvalNote')] : []),
    ...(domains.length > 0 ? [t('register.domainNote', { domains: domains.join(', ') })] : []),
  ]
  if (notes.length === 0) {
    return null
  }
  return (
    <div className="flex items-start gap-2.5 text-sm text-text-muted">
      <Info className="mt-0.5 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
      <div className="min-w-0 space-y-1 break-words">
        {notes.map((note) => (
          <p key={note}>{note}</p>
        ))}
      </div>
    </div>
  )
}

function RegisterForm({
  config,
  onRegistered,
}: {
  readonly config: AuthConfig
  readonly onRegistered: (registered: Registered) => void
}) {
  const { t, locale } = useI18n()
  const client = useQueryClient()
  const register = useRegisterMutation()
  const [draft, setDraft] = useState<RegistrationDraft>(EMPTY_REGISTRATION)
  const [message, setMessage] = useState<string | null>(null)
  const [fields, setFields] = useState<Readonly<Record<string, string>>>(NO_FIELD_ERRORS)
  const change = (changes: Partial<RegistrationDraft>): void =>
    setDraft((current) => ({ ...current, ...changes }))

  const showFailure = (cause: unknown): void => {
    const failure = cause instanceof ApiError ? registrationFailure(cause.code) : null
    if (failure === null) {
      const error = toFormError(cause, {}, {}, locale)
      setMessage(error.message)
      setFields(error.fields)
    } else if (failure.field !== undefined) {
      setMessage(null)
      setFields({ [failure.field]: t(failure.messageKey) })
    } else {
      setMessage(t(failure.messageKey))
      if (failure.closed === true) {
        void client.invalidateQueries({ queryKey: authConfigKey })
      }
    }
    focusFirstInvalid(FORM_ID)
  }

  const submit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setMessage(null)
    const problems = Object.entries(validateRegistration(draft, config.allowed_email_domains))
    setFields(Object.fromEntries(problems.map(([field, key]) => [field, t(key)])))
    if (problems.length > 0) {
      focusFirstInvalid(FORM_ID)
      return
    }
    const body = registerRequest(draft)
    try {
      const result = await register.mutateAsync(body)
      onRegistered({ email: body.email, requiresApproval: result.requires_approval })
    } catch (cause: unknown) {
      showFailure(cause)
    }
  }

  return (
    <form
      id={FORM_ID}
      onSubmit={(event) => void submit(event)}
      className="space-y-4"
      noValidate
    >
      {message !== null && (
        <div
          role="alert"
          className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
        >
          {message}
        </div>
      )}

      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('userForm.firstName')}
          name="first_name"
          value={draft.firstName}
          onChange={(event) => change({ firstName: event.target.value })}
          placeholder={t('register.firstNamePlaceholder')}
          error={fields['first_name']}
          autoComplete="given-name"
          required
          autoFocus
        />
        <Input
          label={t('userForm.lastName')}
          name="last_name"
          value={draft.lastName}
          onChange={(event) => change({ lastName: event.target.value })}
          placeholder={t('register.lastNamePlaceholder')}
          error={fields['last_name']}
          autoComplete="family-name"
          required
        />
      </div>
      <Input
        label={t('users.colUsername')}
        name="username"
        value={draft.username}
        onChange={(event) => change({ username: event.target.value })}
        placeholder={t('users.create.usernamePlaceholder')}
        hint={t('users.create.usernameHint')}
        error={fields['username']}
        autoComplete="username"
        autoCapitalize="none"
        spellCheck={false}
        required
      />
      <Input
        label={t('users.create.emailLabel')}
        name="email"
        type="email"
        value={draft.email}
        onChange={(event) => change({ email: event.target.value })}
        placeholder={t('users.create.emailPlaceholder')}
        error={fields['email']}
        autoComplete="email"
        spellCheck={false}
        required
      />
      <PasswordInput
        label={t('auth.password')}
        name="password"
        value={draft.password}
        onChange={(event) => change({ password: event.target.value })}
        placeholder={t('register.passwordPlaceholder')}
        showLabel={t('auth.showPassword')}
        hideLabel={t('auth.hidePassword')}
        hint={t('users.create.passwordHint')}
        error={fields['password']}
        autoComplete="new-password"
        required
      />
      <PasswordInput
        label={t('register.confirmPassword')}
        name="confirm_password"
        value={draft.confirmPassword}
        onChange={(event) => change({ confirmPassword: event.target.value })}
        placeholder={t('register.confirmPlaceholder')}
        showLabel={t('auth.showPassword')}
        hideLabel={t('auth.hidePassword')}
        error={fields['confirm_password']}
        autoComplete="new-password"
        required
      />

      <div className="pt-2">
        <Button type="submit" variant="primary" loading={register.isPending} className="w-full">
          {register.isPending ? t('register.submitting') : t('register.submit')}
        </Button>
      </div>
    </form>
  )
}

/** Self-registration: /register, for visitors without an account. */
export function RegisterPage() {
  const { t } = useI18n()
  const status = useAuthStore((state) => state.status)
  const configQuery = useAuthConfigQuery()
  const [registered, setRegistered] = useState<Registered | null>(null)

  if (status === 'authenticated') {
    return <Navigate to="/dashboard" replace />
  }

  if (registered !== null) {
    return (
      <AuthPageLayout title={t('register.sentTitle')}>
        <div className="space-y-5">
          <div role="status" className="space-y-3 text-sm text-foreground">
            <p className="break-words">{t('register.sentBody', { email: registered.email })}</p>
            {registered.requiresApproval && <p>{t('register.sentApprovalNote')}</p>}
          </div>
          <div className="space-y-3 border-t border-border pt-5">
            <p className="text-sm text-text-muted">{t('register.sentHelp')}</p>
            <ResendVerification email={registered.email} />
          </div>
          <Link to={LOGIN_ROUTE} className={buttonClassName('ghost', 'md', 'w-full')}>
            {t('auth.backToSignIn')}
          </Link>
        </div>
      </AuthPageLayout>
    )
  }

  const config = configQuery.data
  if (config === undefined) {
    return (
      <AuthPageLayout title={t('register.title')}>
        {configQuery.isError ? (
          <div role="alert" className="space-y-4">
            <p className="text-sm text-foreground">{t('register.loadError')}</p>
            <Button
              variant="secondary"
              className="w-full"
              loading={configQuery.isFetching}
              onClick={() => void configQuery.refetch()}
            >
              {t('common.retry')}
            </Button>
          </div>
        ) : (
          <p role="status" className="text-sm text-text-muted">
            {t('register.loading')}
          </p>
        )}
      </AuthPageLayout>
    )
  }

  const withEmail = canRegister(config)
  const withSso = config.registration_mode !== 'closed' && hasAnyRedirectProvider(config)
  const withExternal = canRegisterWithExternalProvider(config)
  if (!withEmail && !withExternal) {
    return (
      <AuthPageLayout title={t('register.closedTitle')}>
        <div className="space-y-5">
          <p className="text-sm text-foreground">{t('register.closedBody')}</p>
          <Link to={LOGIN_ROUTE} className={buttonClassName('primary', 'md', 'w-full')}>
            {t('auth.backToSignIn')}
          </Link>
        </div>
      </AuthPageLayout>
    )
  }

  return (
    <AuthPageLayout
      title={t('register.title')}
      description={withEmail ? t('register.subtitle') : t('register.googleSubtitle')}
      size={withEmail ? 'md' : 'sm'}
    >
      <div className="space-y-5">
        <RegistrationNotes config={config} />
        {withEmail && <RegisterForm config={config} onRegistered={setRegistered} />}
        {withSso && <SsoSignInButtons config={config} divided={withEmail} />}

        <div className="space-y-1.5 border-t border-border pt-5 text-sm text-text-muted">
          <p>
            {t('auth.haveAccount')}{' '}
            <Link to={LOGIN_ROUTE} className={TEXT_LINK}>
              {t('auth.goToSignIn')}
            </Link>
          </p>
          {withEmail && (
            <p>
              {t('register.noEmailYet')}{' '}
              <Link to={VERIFY_EMAIL_ROUTE} className={TEXT_LINK}>
                {t('resend.action')}
              </Link>
            </p>
          )}
        </div>
      </div>
    </AuthPageLayout>
  )
}
