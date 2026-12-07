import { Navigate, Outlet, useLocation } from 'react-router'
import { useAuthStore } from '../auth/index.ts'

export function ProtectedRoute() {
  const status = useAuthStore((state) => state.status)
  const location = useLocation()

  if (status === 'booting') {
    return (
      <div className="flex min-h-screen items-center justify-center bg-bg px-6 text-foreground">
        <p className="text-sm text-text-muted">Restoring session…</p>
      </div>
    )
  }

  if (status !== 'authenticated') {
    return <Navigate to="/login" replace state={{ from: location }} />
  }

  return <Outlet />
}
