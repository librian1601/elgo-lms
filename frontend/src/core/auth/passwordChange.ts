import { CHANGE_PASSWORD_ROUTE } from '../../features/iam/utils/routes.ts'

/** The code with which the server holds a session at the password change. */
export const PASSWORD_CHANGE_REQUIRED = 'password_change_required'

/** Whether a refused request is the server holding the session at the password change. */
export function isPasswordChangeRequired(status: number, payload: unknown): boolean {
  return (
    status === 403 &&
    typeof payload === 'object' &&
    payload !== null &&
    'code' in payload &&
    payload.code === PASSWORD_CHANGE_REQUIRED
  )
}

/**
 * Where a session that must change its password goes from pathname: to the
 * password change, the one page the server still serves it. Null stays.
 */
export function passwordChangeRedirect(mustChange: boolean, pathname: string): string | null {
  return mustChange && pathname !== CHANGE_PASSWORD_ROUTE ? CHANGE_PASSWORD_ROUTE : null
}
