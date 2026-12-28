/** Paths of the user administration screens, with every id encoded. */

export const USERS_ROUTE = '/admin/users'
export const NEW_USER_ROUTE = `${USERS_ROUTE}/new`
export const IMPORT_USERS_ROUTE = `${USERS_ROUTE}/import`

export function editUserRoute(userId: string): string {
  return `${USERS_ROUTE}/${encodeURIComponent(userId)}/edit`
}

export function userRolesRoute(userId: string): string {
  return `${USERS_ROUTE}/${encodeURIComponent(userId)}/roles`
}

/** The list of registrations that wait for an administrator. */
export const PENDING_USERS_ROUTE = `${USERS_ROUTE}?approval=pending`

/**
 * Public pages, outside the app's layout. The server writes the last two: into
 * the verification email, and into the redirect after signing in with Google.
 */
export const LOGIN_ROUTE = '/login'
export const REGISTER_ROUTE = '/register'
export const VERIFY_EMAIL_ROUTE = '/verify-email'
export const FORGOT_PASSWORD_ROUTE = '/forgot-password'
export const RESET_PASSWORD_ROUTE = '/reset-password'
export const OAUTH_CALLBACK_ROUTE = '/auth/oauth/callback'

/** The signed-in user's own profile. */
export const ACCOUNT_PROFILE_ROUTE = '/account/profile'
/** Where a session that must change its password is held. */
export const CHANGE_PASSWORD_ROUTE = '/account/change-password'
