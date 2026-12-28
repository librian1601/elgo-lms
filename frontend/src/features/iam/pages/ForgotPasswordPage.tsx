import { useQueryClient } from '@tanstack/react-query'
import { MailCheck } from 'lucide-react'
import { useState } from 'react'
import type { FormEvent } from 'react'
import { Link, Navigate } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { Button, buttonClassName, Input } from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { focusFirstInvalid, toFormError } from '../../courses/utils/format.ts'
import { AuthPageLayout } from '../components/AuthPageLayout.tsx'
import {
  authConfigKey,
  useAuthConfigQuery,
  useForgotPasswordMutation,
} from '../registration/hooks.ts'
import {
  canUsePasswordReset,
  validateForgotPasswordEmail,
} from '../registration/passwordResetLogic.ts'
import { LOGIN_ROUTE } from '../utils/routes.ts'

const FORM_ID = 'forgot-password-form'

/** Public password reset request screen: /forgot-password. */
export function ForgotPasswordPage() {
  const { t, locale } = useI18n()
  const status = useAuthStore((state) => state.status)
  const client = useQueryClient()
  const configQuery = useAuthConfigQuery()
  const forgot = useForgotPasswordMutation()

  const [email, setEmail] = useState('')
  const [submittedEmail, setSubmittedEmail] = useState<string | null>(null)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const [emailError, setEmailError] = useState<string | undefined>(undefined)

  if (status === 'authenticated') {
    return <Navigate to="/dashboard" replace />
  }

  if (submittedEmail !== null) {
    return (
      <AuthPageLayout title={t('auth.forgot.sentTitle')}>
        <div className="space-y-5">
          <div
            role="status"
            aria-live="polite"
            className="flex items-start gap-3 rounded-sm border border-success bg-success-soft px-3.5 py-3 text-sm text-success-foreground"
          >
            <MailCheck className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
            <p className="min-w-0 break-words">
              {t('auth.forgot.sentBody', { email: submittedEmail })}
            </p>
          </div>
          <p className="text-xs text-text-muted">{t('auth.forgot.sentHint')}</p>
          <Link to={LOGIN_ROUTE} className={buttonClassName('primary', 'md', 'w-full')}>
            {t('auth.backToSignIn')}
          </Link>
        </div>
      </AuthPageLayout>
    )
  }

  const config = configQuery.data
  if (config === undefined) {
    return (
      <AuthPageLayout title={t('auth.forgot.title')}>
        {configQuery.isError ? (
          <div role="alert" className="space-y-4">
            <p className="text-sm text-foreground">{t('auth.forgot.loadError')}</p>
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
            {t('auth.forgot.loading')}
          </p>
        )}
      </AuthPageLayout>
    )
  }

  if (!canUsePasswordReset(config)) {
    return (
      <AuthPageLayout title={t('auth.forgot.unavailableTitle')}>
        <div className="space-y-5">
          <p className="text-sm text-foreground">{t('auth.forgot.unavailableBody')}</p>
          <Link to={LOGIN_ROUTE} className={buttonClassName('primary', 'md', 'w-full')}>
            {t('auth.backToSignIn')}
          </Link>
        </div>
      </AuthPageLayout>
    )
  }

  const handleSubmit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setErrorMessage(null)
    const validationKey = validateForgotPasswordEmail(email)
    if (validationKey !== null) {
      setEmailError(t(validationKey))
      focusFirstInvalid(FORM_ID)
      return
    }
    setEmailError(undefined)
    const normalized = email.trim()
    try {
      await forgot.mutateAsync(normalized)
      setSubmittedEmail(normalized)
    } catch (cause: unknown) {
      if (cause instanceof ApiError && cause.code === 'smtp_not_configured') {
        void client.invalidateQueries({ queryKey: authConfigKey })
        setErrorMessage(t('auth.forgot.unavailableBody'))
        return
      }
      if (cause instanceof ApiError && cause.status === 429) {
        setErrorMessage(t('auth.forgot.rateLimited'))
        return
      }
      const parsed = toFormError(cause, {}, {}, locale)
      if (parsed.fields['email'] !== undefined) {
        setEmailError(parsed.fields['email'])
        focusFirstInvalid(FORM_ID)
      } else {
        setErrorMessage(parsed.message)
      }
    }
  }

  return (
    <AuthPageLayout title={t('auth.forgot.title')} description={t('auth.forgot.subtitle')}>
      <div className="space-y-5">
        {errorMessage !== null && (
          <div
            role="alert"
            className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
          >
            {errorMessage}
          </div>
        )}

        <form
          id={FORM_ID}
          onSubmit={(event) => {
            void handleSubmit(event)
          }}
          className="space-y-4"
          noValidate
        >
          <Input
            label={t('users.create.emailLabel')}
            name="email"
            type="email"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            placeholder={t('users.create.emailPlaceholder')}
            error={emailError}
            autoComplete="email"
            spellCheck={false}
            required
            autoFocus
          />

          <div className="pt-1">
            <Button type="submit" variant="primary" loading={forgot.isPending} className="w-full">
              {forgot.isPending ? t('auth.forgot.submitting') : t('auth.forgot.submit')}
            </Button>
          </div>
        </form>

        <div className="border-t border-border pt-4 text-center">
          <Link to={LOGIN_ROUTE} className={buttonClassName('ghost', 'sm', 'w-full')}>
            {t('auth.backToSignIn')}
          </Link>
        </div>
      </div>
    </AuthPageLayout>
  )
}
