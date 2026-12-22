import { useMemo } from 'react'
import { useLocation } from 'react-router'
import type { BreadcrumbItem } from '../../../components/layout/breadcrumbItem.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { filterAdminNav, resolveAdminTrail } from './adminNav.ts'
import type { AdminNavSection } from './adminNav.ts'

/** The sections and pages of Site Administration open to the signed-in user. */
export function useAdminNav(): readonly AdminNavSection[] {
  const capabilities = useAuthStore((state) => state.user?.capabilities)
  return useMemo(() => filterAdminNav(capabilities ?? []), [capabilities])
}

/**
 * The breadcrumbs above a screen that sits below an admin page, such as a form,
 * which adds a last one of its own. `parentTo` is the exact address of the page
 * it belongs to, when that carries a query.
 */
export function useAdminParentCrumbs(parentTo?: string): readonly BreadcrumbItem[] {
  const { pathname } = useLocation()
  const { t } = useI18n()
  const crumbs = resolveAdminTrail(pathname)?.crumbs ?? []
  return crumbs.map((crumb, index) => ({
    label: t(crumb.labelKey),
    to: index === crumbs.length - 1 ? (parentTo ?? crumb.path) : crumb.path,
  }))
}
