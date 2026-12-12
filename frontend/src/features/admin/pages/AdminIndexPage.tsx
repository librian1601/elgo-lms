import { Navigate } from 'react-router'
import { useHasAnyCapability, useHasCapability } from '../../../core/auth/index.ts'
import { RequireCapability } from '../../../core/router/RequireCapability.tsx'
import { GeneralSettingsPage } from './GeneralSettingsPage.tsx'

/**
 * Renders General & Language at `/admin` for system administrators, or redirects
 * specialized admins (user/role or category managers) to their first permitted tab.
 */
export function AdminIndexPage() {
  const canManageSystem = useHasCapability('system:manage')
  const canManageUsersOrRoles = useHasAnyCapability(['user:manage', 'role:assign'])
  const canViewCohorts = useHasAnyCapability(['cohort:view', 'cohort:manage'])
  const canManageCategories = useHasCapability('category:manage')

  if (canManageSystem) {
    return <GeneralSettingsPage />
  }
  if (canManageUsersOrRoles) {
    return <Navigate to="/admin/users" replace />
  }
  if (canViewCohorts) {
    return <Navigate to="/admin/cohorts" replace />
  }
  if (canManageCategories) {
    return <Navigate to="/admin/categories" replace />
  }
  return (
    <RequireCapability capability="system:manage">
      <GeneralSettingsPage />
    </RequireCapability>
  )
}
