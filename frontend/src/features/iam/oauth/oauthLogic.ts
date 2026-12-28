import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import type { AuthConfig } from '../registration/types.ts'

// Pure rules for Google OAuth 2, Generic OIDC, LDAP / AD, and CAS sign-in,
// kept free of React/Vite imports so node:test runs them directly.

const GOOGLE_START_PATH = '/api/v1/auth/oauth/google/start'
const GOOGLE_CALLBACK_PATH = '/api/v1/auth/oauth/google/callback'
const OIDC_START_PATH = '/api/v1/auth/oidc/start'
const OIDC_CALLBACK_PATH = '/api/v1/auth/oidc/callback'
const CAS_START_PATH = '/api/v1/auth/cas/start'
const CAS_CALLBACK_PATH = '/api/v1/auth/cas/callback'

function callbackUrl(apiBaseUrl: string, pageOrigin: string, path: string): string {
  return new URL(`${apiBaseUrl === '' ? pageOrigin : apiBaseUrl}${path}`).href
}

/** Where the browser itself must go: the server answers with a redirect to Google. */
export function googleStartUrl(apiBaseUrl: string): string {
  return `${apiBaseUrl}${GOOGLE_START_PATH}`
}

export function oidcStartUrl(apiBaseUrl: string): string {
  return `${apiBaseUrl}${OIDC_START_PATH}`
}

export function casStartUrl(apiBaseUrl: string): string {
  return `${apiBaseUrl}${CAS_START_PATH}`
}

/**
 * The redirect URI as this browser reaches the API. The base is empty when the
 * API serves the portal itself.
 */
export function googleRedirectUri(apiBaseUrl: string, pageOrigin: string): string {
  return callbackUrl(apiBaseUrl, pageOrigin, GOOGLE_CALLBACK_PATH)
}

export function oidcRedirectUri(apiBaseUrl: string, pageOrigin: string): string {
  return callbackUrl(apiBaseUrl, pageOrigin, OIDC_CALLBACK_PATH)
}

export function casCallbackUri(apiBaseUrl: string, pageOrigin: string): string {
  return callbackUrl(apiBaseUrl, pageOrigin, CAS_CALLBACK_PATH)
}

/**
 * Whether the server would send people back to another address than the one they
 * started from. The cookie that ties an attempt to the browser is then missing,
 * and every attempt fails.
 */
export function isOtherRedirectUri(serverUri: string, browserUri: string): boolean {
  return !URL.canParse(serverUri) || new URL(serverUri).href !== browserUri
}

/** An account made through Google needs no verification email, so no SMTP either. */
export function canRegisterWithGoogle(config: AuthConfig): boolean {
  return config.registration_mode !== 'closed' && config.google_oauth_enabled
}

/** Whether any redirect-based SSO provider (Google, OIDC, or CAS) is enabled. */
export function hasAnyRedirectProvider(config: AuthConfig | undefined): boolean {
  if (config === undefined) {
    return false
  }
  return config.google_oauth_enabled || config.oidc_enabled || config.cas_enabled
}

/** Whether visitors can register using at least one enabled external provider. */
export function canRegisterWithExternalProvider(config: AuthConfig): boolean {
  return (
    config.registration_mode !== 'closed' &&
    (config.google_oauth_enabled || config.oidc_enabled || config.cas_enabled || config.ldap_enabled)
  )
}

/** Why no session was opened, by the `code` of the callback. */
const ERROR_KEYS: Readonly<Record<string, TranslationKey>> = {
  oauth_disabled: 'oauth.error.disabled',
  oauth_unavailable: 'oauth.error.unavailable',
  oauth_failed: 'oauth.error.failed',
  oidc_disabled: 'oauth.error.oidcDisabled',
  oidc_unavailable: 'oauth.error.oidcUnavailable',
  oidc_failed: 'oauth.error.oidcFailed',
  cas_disabled: 'oauth.error.casDisabled',
  cas_unavailable: 'oauth.error.casUnavailable',
  cas_failed: 'oauth.error.casFailed',
  invalid_ticket: 'oauth.error.invalidTicket',
  provider_error: 'oauth.error.providerError',
  invalid_state: 'oauth.error.invalidState',
  email_unverified: 'oauth.error.emailUnverified',
  registration_closed: 'oauth.error.registrationClosed',
  email_domain_not_allowed: 'oauth.error.domain',
  account_suspended: 'auth.accountSuspended',
  login_disabled: 'auth.loginDisabled',
  account_rejected: 'auth.accountRejected',
  identity_conflict: 'oauth.error.identityConflict',
}

/** Error codes returned by POST /api/v1/auth/ldap/login. */
const LDAP_ERROR_KEYS: Readonly<Record<string, TranslationKey>> = {
  invalid_credentials: 'auth.ldap.invalidCredentials',
  ldap_disabled: 'auth.ldap.disabled',
  ldap_unavailable: 'auth.ldap.unavailable',
  registration_closed: 'auth.ldap.registrationClosed',
  account_pending_approval: 'auth.pendingApproval',
  account_suspended: 'auth.accountSuspended',
  login_disabled: 'auth.loginDisabled',
  account_rejected: 'auth.accountRejected',
  email_domain_not_allowed: 'oauth.error.domain',
  identity_conflict: 'oauth.error.identityConflict',
  rate_limited: 'auth.forgot.rateLimited',
}

export function ldapErrorKey(code: string): TranslationKey | undefined {
  return Object.hasOwn(LDAP_ERROR_KEYS, code) ? LDAP_ERROR_KEYS[code] : undefined
}

export type OAuthOutcome =
  /** The refresh cookie is set; the access token still has to be fetched. */
  | { readonly kind: 'success' }
  /** The user turned back at the identity provider. */
  | { readonly kind: 'cancelled' }
  /** The account exists, and waits for an administrator. */
  | { readonly kind: 'pending' }
  | { readonly kind: 'error'; readonly messageKey: TranslationKey }

/**
 * What /auth/oauth/callback?status=…&code=… says. Anyone can write such a link,
 * so nothing of it is shown: what is unknown gets the general message.
 */
export function oauthOutcome(params: URLSearchParams): OAuthOutcome {
  switch (params.get('status')) {
    case 'success':
      return { kind: 'success' }
    case 'cancelled':
      return { kind: 'cancelled' }
    case 'pending_approval':
      return { kind: 'pending' }
    default: {
      const code = params.get('code') ?? ''
      const known = Object.hasOwn(ERROR_KEYS, code) ? ERROR_KEYS[code] : undefined
      return { kind: 'error', messageKey: known ?? 'oauth.error.failed' }
    }
  }
}

/** Router state for the sign-in page after turning back at an SSO provider. */
export const GOOGLE_CANCELLED_STATE = { googleCancelled: true } as const

export function isGoogleCancelled(state: unknown): boolean {
  return (
    typeof state === 'object' &&
    state !== null &&
    'googleCancelled' in state &&
    state.googleCancelled === true
  )
}
