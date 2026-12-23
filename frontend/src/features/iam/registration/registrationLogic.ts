import type { SessionNoticeCode, SignInRefusalCode } from '../../../core/auth/authStore.ts'
import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import type { AuthConfig, RegisterRequest, VerifyEmailResponse } from './types.ts'

// The rules of the public account pages, without React or Vite, so that the
// node test runner can load them.

/** Why the server refuses an account, in the reader's language. */
const REFUSAL_KEYS: Readonly<Record<SignInRefusalCode, TranslationKey>> = {
  account_suspended: 'auth.accountSuspended',
  login_disabled: 'auth.loginDisabled',
  email_not_verified: 'auth.emailNotVerified',
  account_pending_approval: 'auth.pendingApproval',
  account_rejected: 'auth.accountRejected',
}

const NOTICE_KEYS: Readonly<Record<SessionNoticeCode, TranslationKey>> = {
  session_expired: 'auth.sessionExpired',
  session_ended: 'auth.sessionEnded',
  password_changed: 'auth.passwordChanged',
  ...REFUSAL_KEYS,
}

function lookup(
  table: Readonly<Record<string, TranslationKey>>,
  code: string,
): TranslationKey | undefined {
  return Object.hasOwn(table, code) ? table[code] : undefined
}

export function signInRefusalKey(code: string): TranslationKey | undefined {
  return lookup(REFUSAL_KEYS, code)
}

/** Nothing is wrong with these accounts: one more step is still to come. */
export function isAwaitingStep(code: string): boolean {
  return code === 'email_not_verified' || code === 'account_pending_approval'
}

export function sessionNoticeKey(code: string): TranslationKey | undefined {
  return lookup(NOTICE_KEYS, code)
}

/**
 * Registering with an email address and a password. Without email nobody could
 * verify the address, so it needs both.
 */
export function canRegister(config: AuthConfig): boolean {
  return config.registration_mode !== 'closed' && config.smtp_configured
}

export interface RegistrationDraft {
  readonly firstName: string
  readonly lastName: string
  readonly username: string
  readonly email: string
  readonly password: string
  readonly confirmPassword: string
}

export const EMPTY_REGISTRATION: RegistrationDraft = {
  firstName: '',
  lastName: '',
  username: '',
  email: '',
  password: '',
  confirmPassword: '',
}

/** The fields of the form, by the names the server uses in its answers. */
export type RegistrationField =
  | 'first_name'
  | 'last_name'
  | 'username'
  | 'email'
  | 'password'
  | 'confirm_password'

export type RegistrationErrors = Readonly<Partial<Record<RegistrationField, TranslationKey>>>

const MAX_NAME_LENGTH = 100
const MAX_EMAIL_LENGTH = 254
const MIN_PASSWORD_LENGTH = 8
const MAX_PASSWORD_LENGTH = 128
const USERNAME_PATTERN = /^[a-z0-9._-]{3,64}$/
// Only catches slips; the server decides, and the verification email proves it.
const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export function isEmailAddress(value: string): boolean {
  const email = value.trim()
  return email.length <= MAX_EMAIL_LENGTH && EMAIL_PATTERN.test(email)
}

/** An empty list allows every domain; subdomains of a listed one are not included. */
export function isAllowedDomain(email: string, domains: readonly string[]): boolean {
  const domain = email.slice(email.lastIndexOf('@') + 1).trim().toLowerCase()
  return domains.length === 0 || domains.includes(domain)
}

function nameError(name: string): TranslationKey | undefined {
  const trimmed = name.trim()
  if (trimmed === '') {
    return 'register.error.required'
  }
  return [...trimmed].length > MAX_NAME_LENGTH ? 'register.error.nameLength' : undefined
}

function emailError(email: string, domains: readonly string[]): TranslationKey | undefined {
  if (email.trim() === '') {
    return 'register.error.required'
  }
  if (!isEmailAddress(email)) {
    return 'register.error.email'
  }
  return isAllowedDomain(email, domains) ? undefined : 'register.error.domain'
}

/** The problems the server would report too, found before anything is sent. */
export function validateRegistration(
  draft: RegistrationDraft,
  allowedDomains: readonly string[],
): RegistrationErrors {
  // Counted in characters, as the server does, not in UTF-16 units.
  const passwordLength = [...draft.password].length
  const found: Readonly<Record<RegistrationField, TranslationKey | undefined>> = {
    first_name: nameError(draft.firstName),
    last_name: nameError(draft.lastName),
    username: USERNAME_PATTERN.test(draft.username.trim().toLowerCase())
      ? undefined
      : 'register.error.username',
    email: emailError(draft.email, allowedDomains),
    password:
      passwordLength < MIN_PASSWORD_LENGTH || passwordLength > MAX_PASSWORD_LENGTH
        ? 'register.error.password'
        : undefined,
    confirm_password:
      draft.confirmPassword === draft.password ? undefined : 'register.error.passwordMismatch',
  }
  return Object.fromEntries(Object.entries(found).filter(([, key]) => key !== undefined))
}

/** The password goes out as typed; everything else is trimmed. */
export function registerRequest(draft: RegistrationDraft): RegisterRequest {
  return {
    first_name: draft.firstName.trim(),
    last_name: draft.lastName.trim(),
    username: draft.username.trim().toLowerCase(),
    email: draft.email.trim(),
    password: draft.password,
  }
}

export interface RegistrationFailure {
  readonly messageKey: TranslationKey
  /** The field to correct, when it is one. */
  readonly field?: RegistrationField
  /** Registration closed while the form was open. */
  readonly closed?: boolean
}

const REGISTRATION_FAILURES: Readonly<Record<string, RegistrationFailure>> = {
  registration_closed: { messageKey: 'register.closedBody', closed: true },
  smtp_not_configured: { messageKey: 'register.closedBody', closed: true },
  email_taken: { messageKey: 'register.error.emailTaken', field: 'email' },
  username_taken: { messageKey: 'register.error.usernameTaken', field: 'username' },
  // Two people registering the same names at once: the server cannot tell which.
  conflict: { messageKey: 'register.error.conflict' },
  email_domain_not_allowed: { messageKey: 'register.error.domain', field: 'email' },
  email_delivery_failed: { messageKey: 'register.error.delivery' },
}

/** Null for a failure that has no wording of its own here. */
export function registrationFailure(code: string): RegistrationFailure | null {
  return Object.hasOwn(REGISTRATION_FAILURES, code) ? (REGISTRATION_FAILURES[code] ?? null) : null
}

/**
 * What the verification page shows: `active` may sign in, `pending` waits for an
 * administrator, `invalid` needs another link, and `failed` may simply be retried.
 */
export type VerificationOutcome = 'active' | 'pending' | 'rejected' | 'invalid' | 'failed'

export function verificationOutcome(result: VerifyEmailResponse): VerificationOutcome {
  if (!result.verified) {
    return 'invalid'
  }
  return result.approval_status === 'approved' ? 'active' : result.approval_status
}

/** `code` is null when the server could not be reached. */
export function verificationFailure(code: string | null): VerificationOutcome {
  return code === 'invalid_or_expired_token' ? 'invalid' : 'failed'
}

export const VERIFY_EMAIL_KEY = ['iam', 'verify-email'] as const

/**
 * A link can be spent only once, so it must be sent only once. StrictMode mounts
 * the page twice, which would report a good link as invalid: as a query, both
 * mounts share one request and its answer. `verify` must not take the query's
 * abort signal, since that would cancel the request on the first unmount.
 */
export function verifyEmailOptions(
  token: string,
  verify: (token: string) => Promise<VerifyEmailResponse>,
) {
  return {
    queryKey: [...VERIFY_EMAIL_KEY, token] as const,
    queryFn: () => verify(token),
    enabled: token !== '',
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: Number.POSITIVE_INFINITY,
    retry: false,
    refetchOnReconnect: false,
    refetchOnWindowFocus: false,
  }
}
