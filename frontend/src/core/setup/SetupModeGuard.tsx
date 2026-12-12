import { Navigate, Outlet, useLocation } from 'react-router'
import { INSTALL_PATH, useSetupModeStore } from './setupMode.ts'

/**
 * Root layout route: once any request learns that the backend is in Setup Mode,
 * every page gives way to the web installer instead of showing broken errors.
 */
export function SetupModeGuard() {
  const setupRequired = useSetupModeStore((state) => state.setupRequired)
  const { pathname } = useLocation()

  if (setupRequired && pathname !== INSTALL_PATH) {
    return <Navigate to={INSTALL_PATH} replace />
  }
  return <Outlet />
}
