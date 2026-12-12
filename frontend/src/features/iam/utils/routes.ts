/** Paths of the user administration screens, with every id encoded. */

export const ADMIN_ROUTE = '/admin'
export const USERS_ROUTE = '/admin/users'
export const NEW_USER_ROUTE = `${USERS_ROUTE}/new`
export const IMPORT_USERS_ROUTE = `${USERS_ROUTE}/import`

export function editUserRoute(userId: string): string {
  return `${USERS_ROUTE}/${encodeURIComponent(userId)}/edit`
}

export function userRolesRoute(userId: string): string {
  return `${USERS_ROUTE}/${encodeURIComponent(userId)}/roles`
}

/** The signed-in user's own profile. */
export const ACCOUNT_PROFILE_ROUTE = '/account/profile'
/** Where a session that must change its password is held. */
export const CHANGE_PASSWORD_ROUTE = '/account/change-password'
