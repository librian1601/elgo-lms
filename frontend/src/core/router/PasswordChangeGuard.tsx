import { Navigate, Outlet, useLocation } from 'react-router'
import { passwordChangeRedirect, useMustChangePassword } from '../auth/index.ts'

/**
 * Holds a session that must change its password at the password change: the
 * server refuses it everything else, so no other page could work anyway.
 */
export function PasswordChangeGuard() {
  const mustChange = useMustChangePassword()
  const { pathname } = useLocation()

  const target = passwordChangeRedirect(mustChange, pathname)
  return target !== null ? <Navigate to={target} replace /> : <Outlet />
}
