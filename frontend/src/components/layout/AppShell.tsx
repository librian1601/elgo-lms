import {
  BookOpen,
  FolderTree,
  LayoutDashboard,
  LogOut,
  Moon,
  Palette,
  PanelLeftClose,
  PanelLeftOpen,
  PanelRightClose,
  PanelRightOpen,
  Sun,
  Users,
  X,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router'
import { logoutSession, useAuthStore, useHasCapability } from '../../core/auth/index.ts'
import { ExtensionSlot } from '../../core/plugins/index.ts'
import { useTheme } from '../../core/theme/index.ts'
import { useMediaQuery, useUiStore } from '../../core/ui/index.ts'
import { Button, cn } from '../ui/index.ts'
import { BrandLogo } from './BrandLogo.tsx'
import { RightWidgetPanelContent } from './RightWidgetPanel.tsx'

export interface AppShellProps {
  readonly defaultWidgetsOpen?: boolean
}

interface RouteShellMeta {
  readonly title: string
  readonly context: string
  readonly defaultWidgetsOpen: boolean
  readonly wide?: boolean
}

const DEFAULT_ROUTE_META: RouteShellMeta = {
  title: 'Workspace',
  context: 'Academic portal',
  defaultWidgetsOpen: true,
}

const ROUTE_SHELL_META: Readonly<Record<string, RouteShellMeta>> = {
  '/dashboard': {
    title: 'Dashboard',
    context: 'Academic workspace',
    defaultWidgetsOpen: true,
  },
  '/admin/users': {
    title: 'Users',
    context: 'Account directory',
    defaultWidgetsOpen: false,
  },
  '/courses': {
    title: 'Courses',
    context: 'Course catalog',
    defaultWidgetsOpen: true,
  },
  '/admin/categories': {
    title: 'Categories',
    context: 'Course organisation',
    defaultWidgetsOpen: false,
  },
  '/admin/theme': {
    title: 'Tampilan & Tema',
    context: 'Identitas institusi',
    defaultWidgetsOpen: false,
    wide: true,
  },
}

const COURSE_WORKSPACE_META: RouteShellMeta = {
  title: 'Courses',
  context: 'Course workspace',
  defaultWidgetsOpen: true,
}

// A reading screen: the widgets stay out of the way until asked for.
const COURSE_ACTIVITY_META: RouteShellMeta = {
  title: 'Courses',
  context: 'Course activity',
  defaultWidgetsOpen: false,
}

function resolveRouteMeta(pathname: string): RouteShellMeta {
  if (pathname.startsWith('/courses/') && pathname.includes('/activities/')) {
    return COURSE_ACTIVITY_META
  }
  if (pathname.startsWith('/courses/')) {
    return COURSE_WORKSPACE_META
  }
  return ROUTE_SHELL_META[pathname] ?? DEFAULT_ROUTE_META
}

interface SidebarContentProps {
  readonly canReadUsers: boolean
  readonly canManageCategories: boolean
  readonly canManageSystem: boolean
  readonly brandSubtitle: string
  readonly sidebarContext: Readonly<Record<string, unknown>>
  readonly userFullName: string | null
  readonly userUsername: string | null
  readonly mode: 'light' | 'dark'
  readonly isLoggingOut: boolean
  readonly showCloseButton?: boolean
  readonly onClose?: () => void
  readonly onToggleTheme: () => void
  readonly onLogout: () => void
}

function SidebarContent({
  canReadUsers,
  canManageCategories,
  canManageSystem,
  brandSubtitle,
  sidebarContext,
  userFullName,
  userUsername,
  mode,
  isLoggingOut,
  showCloseButton = false,
  onClose,
  onToggleTheme,
  onLogout,
}: SidebarContentProps) {
  const navLinkClass = ({ isActive }: { readonly isActive: boolean }): string =>
    cn(
      'flex items-center gap-2.5 rounded-sm px-3 py-2 text-sm transition-colors',
      'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
      isActive
        ? 'bg-surface-muted font-medium text-foreground'
        : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
    )

  return (
    <div className="flex h-full w-60 flex-col justify-between">
      <div className="flex min-h-0 flex-1 flex-col">
        <div className="flex h-14 shrink-0 items-center justify-between border-b border-border px-4">
          <Link
            to="/dashboard"
            onClick={onClose}
            className="min-w-0 rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <BrandLogo compact subtitle={brandSubtitle} />
          </Link>

          {showCloseButton && (
            <Button
              variant="ghost"
              size="sm"
              onClick={onClose}
              aria-label="Close navigation sidebar"
              className="shrink-0 px-2"
            >
              <X className="h-4 w-4" aria-hidden="true" />
            </Button>
          )}
        </div>

        <nav aria-label="Main navigation" className="flex-1 space-y-1 overflow-y-auto overscroll-contain px-3 py-4">
          <NavLink to="/dashboard" end className={navLinkClass} onClick={onClose}>
            <LayoutDashboard className="h-4 w-4 shrink-0" aria-hidden="true" />
            <span>Dashboard</span>
          </NavLink>

          <NavLink to="/courses" className={navLinkClass} onClick={onClose}>
            <BookOpen className="h-4 w-4 shrink-0" aria-hidden="true" />
            <span>Courses</span>
          </NavLink>

          {canManageCategories && (
            <NavLink to="/admin/categories" className={navLinkClass} onClick={onClose}>
              <FolderTree className="h-4 w-4 shrink-0" aria-hidden="true" />
              <span>Categories</span>
            </NavLink>
          )}

          {canReadUsers && (
            <NavLink to="/admin/users" className={navLinkClass} onClick={onClose}>
              <Users className="h-4 w-4 shrink-0" aria-hidden="true" />
              <span>Users</span>
            </NavLink>
          )}

          {canManageSystem && (
            <NavLink to="/admin/theme" className={navLinkClass} onClick={onClose}>
              <Palette className="h-4 w-4 shrink-0" aria-hidden="true" />
              <span>Tampilan &amp; Tema</span>
            </NavLink>
          )}

          <ExtensionSlot
            name="app.sidebar.items"
            context={sidebarContext}
            className="mt-3 space-y-1 border-t border-border pt-3"
          />
        </nav>
      </div>

      <div className="shrink-0 space-y-3 border-t border-border px-4 py-4">
        {userFullName !== null && userUsername !== null && (
          <div className="min-w-0 space-y-0.5 px-1">
            <p className="truncate text-sm font-medium text-foreground">{userFullName}</p>
            <p className="truncate text-xs text-text-muted">@{userUsername}</p>
          </div>
        )}

        <div className="flex items-center gap-2">
          <Button
            variant="secondary"
            size="sm"
            onClick={onToggleTheme}
            aria-label={`Switch to ${mode === 'dark' ? 'light' : 'dark'} theme`}
            className="flex-1"
          >
            {mode === 'dark' ? (
              <Sun className="h-3.5 w-3.5" aria-hidden="true" />
            ) : (
              <Moon className="h-3.5 w-3.5" aria-hidden="true" />
            )}
            <span>{mode === 'dark' ? 'Light' : 'Dark'}</span>
          </Button>

          <Button
            variant="ghost"
            size="sm"
            loading={isLoggingOut}
            onClick={onLogout}
          >
            <LogOut className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{isLoggingOut ? 'Signing out…' : 'Sign out'}</span>
          </Button>
        </div>
      </div>
    </div>
  )
}

export function AppShell({ defaultWidgetsOpen }: AppShellProps) {
  const navigate = useNavigate()
  const location = useLocation()
  const user = useAuthStore((state) => state.user)
  const canReadUsers = useHasCapability('user:read')
  const canManageCategories = useHasCapability('category:manage')
  const canManageSystem = useHasCapability('system:manage')
  const { mode, toggleMode, theme } = useTheme()
  const brandSubtitle = theme.institution_tagline?.trim() || 'Academic workspace'

  const sidebarCollapsed = useUiStore((state) => state.sidebarCollapsed)
  const toggleSidebarCollapsed = useUiStore((state) => state.toggleSidebarCollapsed)
  const widgetPanelOpen = useUiStore((state) => state.widgetPanelOpen)
  const toggleWidgetPanelOpen = useUiStore((state) => state.toggleWidgetPanelOpen)

  const isDesktopSidebar = useMediaQuery('(min-width: 1024px)')
  const isDesktopWidgets = useMediaQuery('(min-width: 1280px)')

  // Key mobile drawers & focus-route widget overrides to pathname so navigating
  // automatically closes drawers and restores focus-route defaults without effects.
  const [mobileSidebarPath, setMobileSidebarPath] = useState<string | null>(null)
  const [mobileWidgetsPath, setMobileWidgetsPath] = useState<string | null>(null)
  const [focusWidgetOpenPath, setFocusWidgetOpenPath] = useState<string | null>(null)
  const [isLoggingOut, setIsLoggingOut] = useState(false)

  const routeMeta = resolveRouteMeta(location.pathname)
  const effectiveDefaultWidgetsOpen = defaultWidgetsOpen ?? routeMeta.defaultWidgetsOpen

  const isMobileSidebarOpen = !isDesktopSidebar && mobileSidebarPath === location.pathname
  const isMobileWidgetsOpen = !isDesktopWidgets && mobileWidgetsPath === location.pathname

  const isDesktopSidebarOpen = isDesktopSidebar && !sidebarCollapsed
  const isDesktopWidgetsOpen =
    isDesktopWidgets &&
    (effectiveDefaultWidgetsOpen
      ? widgetPanelOpen
      : focusWidgetOpenPath === location.pathname)

  const isSidebarVisible = isDesktopSidebar ? isDesktopSidebarOpen : isMobileSidebarOpen
  const isWidgetsVisible = isDesktopWidgets ? isDesktopWidgetsOpen : isMobileWidgetsOpen
  const hasOpenMobileDrawer = isMobileSidebarOpen || isMobileWidgetsOpen

  useEffect(() => {
    if (!hasOpenMobileDrawer) {
      return
    }
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'

    const handleKeyDown = (event: KeyboardEvent): void => {
      if (event.key === 'Escape') {
        event.preventDefault()
        setMobileSidebarPath(null)
        setMobileWidgetsPath(null)
      }
    }

    window.addEventListener('keydown', handleKeyDown)
    return () => {
      document.body.style.overflow = previousOverflow
      window.removeEventListener('keydown', handleKeyDown)
    }
  }, [hasOpenMobileDrawer])

  const sidebarContext = useMemo(
    () => ({
      userId: user?.id ?? null,
      capabilities: user?.capabilities ?? [],
      themeMode: mode,
      pathname: location.pathname,
    }),
    [location.pathname, mode, user?.capabilities, user?.id],
  )

  const handleToggleSidebar = (): void => {
    if (isDesktopSidebar) {
      toggleSidebarCollapsed()
      return
    }
    setMobileWidgetsPath(null)
    setMobileSidebarPath((current) =>
      current === location.pathname ? null : location.pathname,
    )
  }

  const handleToggleWidgets = (): void => {
    if (isDesktopWidgets) {
      if (effectiveDefaultWidgetsOpen) {
        toggleWidgetPanelOpen()
      } else {
        setFocusWidgetOpenPath((current) =>
          current === location.pathname ? null : location.pathname,
        )
      }
      return
    }
    setMobileSidebarPath(null)
    setMobileWidgetsPath((current) =>
      current === location.pathname ? null : location.pathname,
    )
  }

  const handleLogout = async (): Promise<void> => {
    setIsLoggingOut(true)
    try {
      await logoutSession()
      void navigate('/login', { replace: true })
    } finally {
      setIsLoggingOut(false)
    }
  }

  return (
    <div className="flex min-h-screen bg-bg text-foreground">
      <a
        href="#workspace-main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-sm focus:bg-primary focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground"
      >
        Skip to main content
      </a>

      {/* Desktop Left Sidebar (>= 1024px) */}
      <aside
        id={isDesktopSidebar ? 'app-sidebar' : undefined}
        aria-label="Primary sidebar"
        aria-hidden={!isDesktopSidebarOpen}
        inert={!isDesktopSidebarOpen}
        className={cn(
          'hidden shrink-0 overflow-hidden bg-surface transition-[width] duration-200 ease-out motion-reduce:transition-none lg:sticky lg:top-0 lg:block lg:h-screen',
          isDesktopSidebarOpen ? 'w-60 border-r border-border' : 'w-0 border-r-0',
        )}
      >
        <SidebarContent
          canReadUsers={canReadUsers}
          canManageCategories={canManageCategories}
          canManageSystem={canManageSystem}
          brandSubtitle={brandSubtitle}
          sidebarContext={sidebarContext}
          userFullName={user?.full_name ?? null}
          userUsername={user?.username ?? null}
          mode={mode}
          isLoggingOut={isLoggingOut}
          onToggleTheme={toggleMode}
          onLogout={() => {
            void handleLogout()
          }}
        />
      </aside>

      {/* Mobile / Tablet Left Sidebar Drawer (< 1024px) */}
      {isMobileSidebarOpen && (
        <div
          className="fixed inset-0 z-40 flex bg-overlay lg:hidden"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) {
              setMobileSidebarPath(null)
            }
          }}
        >
          <aside
            id="app-sidebar"
            role="dialog"
            aria-modal="true"
            aria-label="Navigation menu"
            className="h-full w-60 max-w-[85vw] border-r border-border bg-surface shadow-md"
          >
            <SidebarContent
              canReadUsers={canReadUsers}
              canManageCategories={canManageCategories}
              canManageSystem={canManageSystem}
              brandSubtitle={brandSubtitle}
              sidebarContext={sidebarContext}
              userFullName={user?.full_name ?? null}
              userUsername={user?.username ?? null}
              mode={mode}
              isLoggingOut={isLoggingOut}
              showCloseButton
              onClose={() => setMobileSidebarPath(null)}
              onToggleTheme={toggleMode}
              onLogout={() => {
                void handleLogout()
              }}
            />
          </aside>
        </div>
      )}

      {/* Center Workspace */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-14 shrink-0 items-center justify-between gap-3 border-b border-border bg-surface/95 px-4 backdrop-blur-xs sm:px-6">
          <div className="flex min-w-0 items-center gap-3">
            <Button
              variant="ghost"
              size="sm"
              onClick={handleToggleSidebar}
              aria-expanded={isSidebarVisible}
              aria-controls="app-sidebar"
              aria-label={isSidebarVisible ? 'Hide navigation sidebar' : 'Show navigation sidebar'}
              className="shrink-0 px-2"
            >
              {isSidebarVisible ? (
                <PanelLeftClose className="h-4 w-4" aria-hidden="true" />
              ) : (
                <PanelLeftOpen className="h-4 w-4" aria-hidden="true" />
              )}
            </Button>

            <div className="flex min-w-0 items-baseline gap-2.5">
              <span className="truncate text-sm font-semibold text-foreground">
                {routeMeta.title}
              </span>
              <span
                aria-hidden="true"
                className="hidden text-xs text-border sm:inline"
              >
                /
              </span>
              <span className="hidden truncate text-xs text-text-muted sm:inline">
                {routeMeta.context}
              </span>
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-1.5">
            <Button
              variant="ghost"
              size="sm"
              onClick={toggleMode}
              aria-label={`Switch to ${mode === 'dark' ? 'light' : 'dark'} theme`}
              className="px-2 lg:hidden"
            >
              {mode === 'dark' ? (
                <Sun className="h-4 w-4" aria-hidden="true" />
              ) : (
                <Moon className="h-4 w-4" aria-hidden="true" />
              )}
            </Button>

            <Button
              variant="ghost"
              size="sm"
              onClick={handleToggleWidgets}
              aria-expanded={isWidgetsVisible}
              aria-controls="app-widget-panel"
              aria-label={isWidgetsVisible ? 'Hide widget panel' : 'Show widget panel'}
              className="px-2"
            >
              {isWidgetsVisible ? (
                <PanelRightClose className="h-4 w-4" aria-hidden="true" />
              ) : (
                <PanelRightOpen className="h-4 w-4" aria-hidden="true" />
              )}
              <span className="hidden text-xs sm:inline">Panel</span>
            </Button>
          </div>
        </header>

        <main id="workspace-main" className="min-w-0 flex-1">
          <div
            className={cn(
              'mx-auto w-full px-5 py-7 sm:px-8 sm:py-9',
              routeMeta.wide === true ? 'max-w-6xl' : 'max-w-5xl',
            )}
          >
            <Outlet />
          </div>
        </main>
      </div>

      {/* Desktop Right Widget Panel (>= 1280px) */}
      <aside
        id={isDesktopWidgets ? 'app-widget-panel' : undefined}
        aria-label="Workspace widgets"
        aria-hidden={!isDesktopWidgetsOpen}
        inert={!isDesktopWidgetsOpen}
        className={cn(
          'hidden shrink-0 overflow-hidden bg-surface transition-[width] duration-200 ease-out motion-reduce:transition-none xl:sticky xl:top-0 xl:block xl:h-screen',
          isDesktopWidgetsOpen ? 'w-80 border-l border-border' : 'w-0 border-l-0',
        )}
      >
        <div className="h-full w-80">
          {isDesktopWidgetsOpen && <RightWidgetPanelContent pathname={location.pathname} />}
        </div>
      </aside>

      {/* Mobile / Narrow Desktop Right Widget Drawer (< 1280px) */}
      {isMobileWidgetsOpen && (
        <div
          className="fixed inset-0 z-40 flex justify-end bg-overlay xl:hidden"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) {
              setMobileWidgetsPath(null)
            }
          }}
        >
          <aside
            id="app-widget-panel"
            role="dialog"
            aria-modal="true"
            aria-label="Workspace widgets"
            className="h-full w-80 max-w-[90vw] border-l border-border bg-surface shadow-md"
          >
            <RightWidgetPanelContent
              pathname={location.pathname}
              showCloseButton
              onClose={() => setMobileWidgetsPath(null)}
              onNavigate={() => setMobileWidgetsPath(null)}
            />
          </aside>
        </div>
      )}
    </div>
  )
}
