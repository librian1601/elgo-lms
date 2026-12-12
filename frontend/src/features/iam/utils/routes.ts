/** Paths of the user administration screens, with every id encoded. */

export const ADMIN_ROUTE = '/admin'
export const USERS_ROUTE = '/admin/users'
export const NEW_USER_ROUTE = `${USERS_ROUTE}/new`

export function editUserRoute(userId: string): string {
  return `${USERS_ROUTE}/${encodeURIComponent(userId)}/edit`
}

export function userRolesRoute(userId: string): string {
  return `${USERS_ROUTE}/${encodeURIComponent(userId)}/roles`
}
