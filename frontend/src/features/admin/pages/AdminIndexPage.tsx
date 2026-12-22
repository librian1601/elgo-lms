import { Navigate } from 'react-router'
import { ADMIN_HUB_CAPABILITIES, useAuthStore } from '../../../core/auth/index.ts'
import { RequireAnyCapability } from '../../../core/router/RequireCapability.tsx'
import { defaultAdminRoute } from '../navigation/adminNav.ts'

/** `/admin`: leads to the first section open to the user, or refuses access. */
export function AdminIndexPage() {
  const capabilities = useAuthStore((state) => state.user?.capabilities)
  const target = defaultAdminRoute(capabilities ?? [])

  if (target === null) {
    return <RequireAnyCapability capabilities={ADMIN_HUB_CAPABILITIES}>{null}</RequireAnyCapability>
  }
  return <Navigate to={target} replace />
}
