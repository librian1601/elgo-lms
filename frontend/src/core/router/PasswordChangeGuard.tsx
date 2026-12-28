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
  // Keyed by pathname so an imperative navigate() racing with this guard still
  // remounts <Navigate> and redirects instead of staying stuck on a blank Outlet.
  return target !== null ? <Navigate key={pathname} to={target} replace /> : <Outlet />
}
