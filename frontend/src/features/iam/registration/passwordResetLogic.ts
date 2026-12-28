import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import { isEmailAddress } from './registrationLogic.ts'
import type { AuthConfig } from './types.ts'

// Pure validation and state rules for /forgot-password and /reset-password,
// kept free of Vite/React imports so node:test runs them directly.

const MIN_PASSWORD_LENGTH = 8
const MAX_PASSWORD_LENGTH = 128

export type ResetPasswordField = 'new_password' | 'confirm_password'
export type ResetPasswordErrors = Readonly<Partial<Record<ResetPasswordField, TranslationKey>>>

/** Password reset requires an active SMTP server to deliver single-use links. */
export function canUsePasswordReset(config: AuthConfig | undefined): boolean {
  return config?.smtp_configured === true
}

/** Validates the email address entered on /forgot-password before submission. */
export function validateForgotPasswordEmail(email: string): TranslationKey | null {
  if (email.trim() === '') {
    return 'register.error.required'
  }
  if (!isEmailAddress(email)) {
    return 'register.error.email'
  }
  return null
}

/** Validates the new password and confirmation fields on /reset-password. */
export function validateResetPasswordDraft(
  newPassword: string,
  confirmPassword: string,
): ResetPasswordErrors {
  const length = [...newPassword].length
  const found: Readonly<Record<ResetPasswordField, TranslationKey | undefined>> = {
    new_password:
      length < MIN_PASSWORD_LENGTH || length > MAX_PASSWORD_LENGTH
        ? 'register.error.password'
        : undefined,
    confirm_password:
      confirmPassword === newPassword ? undefined : 'register.error.passwordMismatch',
  }
  return Object.fromEntries(Object.entries(found).filter(([, key]) => key !== undefined))
}

export type ResetPasswordFailureKind = 'invalid_token' | 'rate_limited' | 'other'

export function classifyResetPasswordFailure(
  status: number,
  code: string,
): ResetPasswordFailureKind {
  if (code === 'invalid_or_expired_token') {
    return 'invalid_token'
  }
  if (status === 429 || code === 'rate_limited') {
    return 'rate_limited'
  }
  return 'other'
}
