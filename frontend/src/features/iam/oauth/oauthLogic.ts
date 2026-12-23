import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import type { AuthConfig } from '../registration/types.ts'

// The rules of signing in with Google, without React or Vite, so that the node
// test runner can load them.

const GOOGLE_START_PATH = '/api/v1/auth/oauth/google/start'
const GOOGLE_CALLBACK_PATH = '/api/v1/auth/oauth/google/callback'

/** Where the browser itself must go: the server answers with a redirect to Google. */
export function googleStartUrl(apiBaseUrl: string): string {
  return `${apiBaseUrl}${GOOGLE_START_PATH}`
}

/**
 * The redirect URI as this browser reaches the API. The base is empty when the
 * API serves the portal itself.
 */
export function googleRedirectUri(apiBaseUrl: string, pageOrigin: string): string {
  return new URL(`${apiBaseUrl === '' ? pageOrigin : apiBaseUrl}${GOOGLE_CALLBACK_PATH}`).href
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

/** Why no session was opened, by the `code` of the callback. */
const ERROR_KEYS: Readonly<Record<string, TranslationKey>> = {
  oauth_disabled: 'oauth.error.disabled',
  oauth_unavailable: 'oauth.error.unavailable',
  oauth_failed: 'oauth.error.failed',
  invalid_state: 'oauth.error.invalidState',
  email_unverified: 'oauth.error.emailUnverified',
  registration_closed: 'oauth.error.registrationClosed',
  email_domain_not_allowed: 'oauth.error.domain',
  account_suspended: 'auth.accountSuspended',
  login_disabled: 'auth.loginDisabled',
  account_rejected: 'auth.accountRejected',
  identity_conflict: 'oauth.error.identityConflict',
}

export type OAuthOutcome =
  /** The refresh cookie is set; the access token still has to be fetched. */
  | { readonly kind: 'success' }
  /** The user turned back at Google. */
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

/** Router state for the sign-in page after turning back at Google. */
export const GOOGLE_CANCELLED_STATE = { googleCancelled: true } as const

export function isGoogleCancelled(state: unknown): boolean {
  return (
    typeof state === 'object' &&
    state !== null &&
    'googleCancelled' in state &&
    state.googleCancelled === true
  )
}
