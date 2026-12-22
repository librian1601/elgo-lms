import { useState } from 'react'
import type { FormEvent } from 'react'
import { Button, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { useResendVerificationMutation } from '../registration/hooks.ts'
import { isEmailAddress } from '../registration/registrationLogic.ts'

export interface ResendVerificationProps {
  /** The address to send to. Without it the visitor is asked for one. */
  readonly email?: string
}

/**
 * Asks for another verification email. The server answers the same whether or
 * not the address is registered, and so does the message shown here. It is a
 * form of its own: do not put it inside another one.
 */
export function ResendVerification({ email }: ResendVerificationProps) {
  const { t, locale } = useI18n()
  const resend = useResendVerificationMutation()
  const [typed, setTyped] = useState('')
  const [fieldError, setFieldError] = useState<string | undefined>(undefined)
  const [sentTo, setSentTo] = useState<string | null>(null)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const submit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    const address = (email ?? typed).trim()
    setSentTo(null)
    setErrorMessage(null)
    if (!isEmailAddress(address)) {
      setFieldError(t('register.error.email'))
      return
    }
    setFieldError(undefined)
    try {
      await resend.mutateAsync(address)
      setSentTo(address)
    } catch (cause: unknown) {
      setErrorMessage(toFormError(cause, { 429: t('resend.rateLimited') }, {}, locale).message)
    }
  }

  return (
    <form onSubmit={(event) => void submit(event)} className="space-y-3" noValidate>
      {email === undefined && (
        <Input
          label={t('users.create.emailLabel')}
          name="resend_email"
          type="email"
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
          placeholder={t('users.create.emailPlaceholder')}
          hint={t('resend.emailHint')}
          error={fieldError}
          autoComplete="email"
          spellCheck={false}
          required
        />
      )}
      <Button type="submit" variant="secondary" loading={resend.isPending} className="w-full">
        {resend.isPending ? t('resend.sending') : t('resend.action')}
      </Button>
      <div aria-live="polite" className="text-sm">
        {sentTo !== null && (
          <p className="break-words text-foreground">{t('resend.sent', { email: sentTo })}</p>
        )}
        {errorMessage !== null && <p className="text-danger">{errorMessage}</p>}
      </div>
    </form>
  )
}
