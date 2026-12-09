import { Navigate, Outlet, useLocation } from 'react-router'
import { useAuthStore } from '../auth/index.ts'
import { useI18n } from '../i18n/index.ts'

export function ProtectedRoute() {
  const status = useAuthStore((state) => state.status)
  const location = useLocation()
  const { t } = useI18n()

  if (status === 'booting') {
    return (
      <div className="flex min-h-[60vh] items-center justify-center bg-bg px-6 text-foreground">
        <p className="text-sm text-text-muted">{t('common.restoringSession')}</p>
      </div>
    )
  }

  if (status !== 'authenticated') {
    return <Navigate to="/login" replace state={{ from: location }} />
  }

  return <Outlet />
}
