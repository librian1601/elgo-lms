import {
  Activity,
  FolderTree,
  Globe,
  Languages,
  Megaphone,
  Palette,
  Trash2,
  Users,
  UsersRound,
} from 'lucide-react'
import { useMemo } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router'
import { useContextualSidebar } from '../../../components/layout/contextualSidebarContext.ts'
import type { ContextualSidebarConfig } from '../../../components/layout/contextualSidebarContext.ts'
import { cn } from '../../../components/ui/index.ts'
import {
  ADMIN_HUB_CAPABILITIES,
  useAuthStore,
  useHasAnyCapability,
  useHasCapability,
} from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { useTheme } from '../../../core/theme/index.ts'

export function AdminLayout() {
  const location = useLocation()
  const user = useAuthStore((state) => state.user)
  const { mode } = useTheme()
  const { t } = useI18n()

  const canManageSystem = useHasCapability('system:manage')
  const canReadUsers = useHasCapability('user:read')
  const canManageUsersOrRoles = useHasAnyCapability(['user:manage', 'role:assign'])
  const canViewCohorts = useHasAnyCapability(['cohort:view', 'cohort:manage'])
  const canManageCategories = useHasCapability('category:manage')
  const canAccessAdmin = useHasAnyCapability(ADMIN_HUB_CAPABILITIES)

  // Show Users & Roles inside Site Admin for any admin holding user:read (or direct user/role managers).
  const showUsersSection = canManageUsersOrRoles || (canAccessAdmin && canReadUsers)
  const isGeneralRoute = location.pathname === '/admin' || location.pathname === '/admin/general'

  const slotContext = useMemo(
    () => ({
      section: 'site-administration',
      pathname: location.pathname,
      userId: user?.id ?? null,
      capabilities: user?.capabilities ?? [],
      themeMode: mode,
    }),
    [location.pathname, mode, user?.capabilities, user?.id],
  )

  const sidebarConfig = useMemo<ContextualSidebarConfig>(
    () => ({
      id: 'site-administration',
      title: t('admin.hubTitle'),
      subtitle: t('admin.hubSubtitle'),
      ariaLabel: t('admin.hubTitle'),
      render: ({ onNavigate }) => {
        const itemClass = (active: boolean): string =>
          cn(
            'flex items-center gap-2.5 rounded-sm px-3 py-2 text-sm transition-colors',
            'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
            active
              ? 'bg-surface-muted font-medium text-foreground'
              : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
          )

        return (
          <nav aria-label={t('admin.hubTitle')} className="space-y-1">
            {canManageSystem && (
              <NavLink
                to="/admin/general"
                onClick={onNavigate}
                className={() => itemClass(isGeneralRoute)}
              >
                <Globe className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{t('admin.navGeneral')}</span>
              </NavLink>
            )}

            {canManageSystem && (
              <NavLink
                to="/admin/languages"
                onClick={onNavigate}
                className={({ isActive }) => itemClass(isActive)}
              >
                <Languages className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{t('admin.navLanguages')}</span>
              </NavLink>
            )}

            {canManageSystem && (
              <NavLink
                to="/admin/theme"
                onClick={onNavigate}
                className={({ isActive }) => itemClass(isActive)}
              >
                <Palette className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{t('admin.navTheme')}</span>
              </NavLink>
            )}

            {canManageSystem && (
              <NavLink
                to="/admin/portal"
                onClick={onNavigate}
                className={({ isActive }) => itemClass(isActive)}
              >
                <Megaphone className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{t('portal.admin.nav')}</span>
              </NavLink>
            )}

            {showUsersSection && (
              <NavLink
                to="/admin/users"
                onClick={onNavigate}
                className={({ isActive }) => itemClass(isActive)}
              >
                <Users className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{t('admin.navUsers')}</span>
              </NavLink>
            )}

            {canViewCohorts && (
              <NavLink
                to="/admin/cohorts"
                onClick={onNavigate}
                className={({ isActive }) => itemClass(isActive)}
              >
                <UsersRound className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{t('admin.navCohorts')}</span>
              </NavLink>
            )}

            {canManageCategories && (
              <NavLink
                to="/admin/categories"
                onClick={onNavigate}
                className={({ isActive }) => itemClass(isActive)}
              >
                <FolderTree className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{t('admin.navCategories')}</span>
              </NavLink>
            )}

            {canManageSystem && (
              <NavLink
                to="/admin/trash"
                onClick={onNavigate}
                className={({ isActive }) => itemClass(isActive)}
              >
                <Trash2 className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{t('admin.navTrash')}</span>
              </NavLink>
            )}

            {canAccessAdmin && (
              <NavLink
                to="/admin/system"
                onClick={onNavigate}
                className={({ isActive }) => itemClass(isActive)}
              >
                <Activity className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{t('admin.navSystem')}</span>
              </NavLink>
            )}

            <ExtensionSlot
              name="admin.sidebar.items"
              context={slotContext}
              className="mt-3 space-y-1 border-t border-border pt-3"
            />
          </nav>
        )
      },
    }),
    [
      canAccessAdmin,
      canManageCategories,
      canManageSystem,
      canViewCohorts,
      isGeneralRoute,
      showUsersSection,
      slotContext,
      t,
    ],
  )

  useContextualSidebar(canAccessAdmin ? sidebarConfig : null)

  return <Outlet />
}
