import { CheckCircle2 } from 'lucide-react'
import { useState } from 'react'
import type { FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { Button, buttonClassName, PasswordInput } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import { AuthPageLayout } from '../components/AuthPageLayout.tsx'
import { useResetPasswordMutation } from '../registration/hooks.ts'
import {
  classifyResetPasswordFailure,
  validateResetPasswordDraft,
} from '../registration/passwordResetLogic.ts'
import { FORGOT_PASSWORD_ROUTE, LOGIN_ROUTE } from '../utils/routes.ts'

const FORM_ID = 'reset-password-form'

/** Public password reset completion screen: /reset-password?token=… */
export function ResetPasswordPage() {
  const { t, locale } = useI18n()
  const [params] = useSearchParams()
  const token = params.get('token')?.trim() ?? ''
  const reset = useResetPasswordMutation()

  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [fields, setFields] = useState<Readonly<Record<string, string>>>(NO_FIELD_ERRORS)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const [tokenInvalid, setTokenInvalid] = useState(false)
  const [succeeded, setSucceeded] = useState(false)

  if (token === '' || tokenInvalid) {
    return (
      <AuthPageLayout title={t('auth.reset.invalidTitle')}>
        <div className="space-y-5">
          <p role="alert" className="text-sm text-foreground">
            {t('auth.reset.invalidBody')}
          </p>
          <div className="space-y-2.5">
            <Link to={FORGOT_PASSWORD_ROUTE} className={buttonClassName('primary', 'md', 'w-full')}>
              {t('auth.reset.requestNewLink')}
            </Link>
            <Link to={LOGIN_ROUTE} className={buttonClassName('ghost', 'md', 'w-full')}>
              {t('auth.backToSignIn')}
            </Link>
          </div>
        </div>
      </AuthPageLayout>
    )
  }

  if (succeeded) {
    return (
      <AuthPageLayout title={t('auth.reset.successTitle')}>
        <div className="space-y-5">
          <div
            role="status"
            aria-live="polite"
            className="flex items-start gap-3 rounded-sm border border-success bg-success-soft px-3.5 py-3 text-sm text-success-foreground"
          >
            <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
            <p>{t('auth.reset.successBody')}</p>
          </div>
          <Link to={LOGIN_ROUTE} className={buttonClassName('primary', 'md', 'w-full')}>
            {t('verify.signInNow')}
          </Link>
        </div>
      </AuthPageLayout>
    )
  }

  const handleSubmit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setErrorMessage(null)
    const problems = Object.entries(validateResetPasswordDraft(newPassword, confirmPassword))
    setFields(Object.fromEntries(problems.map(([field, key]) => [field, t(key)])))
    if (problems.length > 0) {
      focusFirstInvalid(FORM_ID)
      return
    }
    try {
      await reset.mutateAsync({ token, new_password: newPassword })
      setNewPassword('')
      setConfirmPassword('')
      setSucceeded(true)
    } catch (cause: unknown) {
      if (cause instanceof ApiError) {
        const kind = classifyResetPasswordFailure(cause.status, cause.code)
        if (kind === 'invalid_token') {
          setTokenInvalid(true)
          return
        }
        if (kind === 'rate_limited') {
          setErrorMessage(t('auth.forgot.rateLimited'))
          return
        }
      }
      const parsed = toFormError(cause, {}, {}, locale)
      setFields(parsed.fields)
      setErrorMessage(Object.keys(parsed.fields).length === 0 ? parsed.message : null)
      focusFirstInvalid(FORM_ID)
    }
  }

  return (
    <AuthPageLayout title={t('auth.reset.title')} description={t('auth.reset.subtitle')}>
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
          <PasswordInput
            label={t('account.password.new')}
            name="new_password"
            value={newPassword}
            onChange={(event) => setNewPassword(event.target.value)}
            placeholder={t('register.passwordPlaceholder')}
            showLabel={t('auth.showPassword')}
            hideLabel={t('auth.hidePassword')}
            hint={t('users.create.passwordHint')}
            error={fields['new_password']}
            autoComplete="new-password"
            required
            autoFocus
          />

          <PasswordInput
            label={t('account.password.confirm')}
            name="confirm_password"
            value={confirmPassword}
            onChange={(event) => setConfirmPassword(event.target.value)}
            placeholder={t('register.confirmPlaceholder')}
            showLabel={t('auth.showPassword')}
            hideLabel={t('auth.hidePassword')}
            error={fields['confirm_password']}
            autoComplete="new-password"
            required
          />

          <div className="pt-1">
            <Button type="submit" variant="primary" loading={reset.isPending} className="w-full">
              {reset.isPending ? t('auth.reset.submitting') : t('auth.reset.submit')}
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
