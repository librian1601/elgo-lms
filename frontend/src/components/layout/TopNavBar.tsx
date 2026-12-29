import {
  Award,
  Bell,
  BookOpen,
  ChevronDown,
  Home,
  LayoutDashboard,
  LogIn,
  LogOut,
  Menu,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Settings,
  Sun,
  UserRound,
  X,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, NavLink, useLocation, useNavigate } from 'react-router'
import {
  ADMIN_HUB_CAPABILITIES,
  logoutSession,
  useAuthStore,
  useHasAnyCapability,
} from '../../core/auth/index.ts'
import { EditModeToggle } from '../../core/editmode/index.ts'
import { useI18n } from '../../core/i18n/index.ts'
import { ExtensionSlot } from '../../core/plugins/index.ts'
import { useTheme } from '../../core/theme/index.ts'
import { Button, buttonClassName, cn } from '../ui/index.ts'
import { MY_CERTIFICATES_ROUTE } from '../../features/certificates/routes.ts'
import { avatarSource } from '../../features/iam/utils/avatar.ts'
import { ACCOUNT_PROFILE_ROUTE } from '../../features/iam/utils/routes.ts'
import { NotificationBell } from '../../features/notifications/components/NotificationBell.tsx'
import { BrandLogo } from './BrandLogo.tsx'

export interface TopNavBarProps {
  readonly hasContextualSidebar: boolean
  readonly isContextualSidebarVisible: boolean
  readonly onToggleContextualSidebar: () => void
}

function extractInitials(fullName: string): string {
  const parts = fullName.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) {
    return 'U'
  }
  const first = parts[0]?.charAt(0) ?? ''
  const last = parts.length > 1 ? (parts[parts.length - 1]?.charAt(0) ?? '') : ''
  return `${first}${last}`.toUpperCase()
}

export function TopNavBar({
  hasContextualSidebar,
  isContextualSidebarVisible,
  onToggleContextualSidebar,
}: TopNavBarProps) {
  const navigate = useNavigate()
  const location = useLocation()
  const status = useAuthStore((state) => state.status)
  const user = useAuthStore((state) => state.user)
  const canAccessAdmin = useHasAnyCapability(ADMIN_HUB_CAPABILITIES)
  const { mode, toggleMode, theme } = useTheme()
  const { t } = useI18n()

  const isAuthenticated = status === 'authenticated' && user !== null
  const primaryRole = user?.roles[0]?.role_name ?? t('nav.memberRoleFallback')
  const brandSubtitle = theme.institution_tagline?.trim() || t('nav.defaultTagline')

  // Path-keyed open states auto-close cleanly on navigation without effects.
  const [mobileMenuPath, setMobileMenuPath] = useState<string | null>(null)
  const [profileMenuPath, setProfileMenuPath] = useState<string | null>(null)
  const [isLoggingOut, setIsLoggingOut] = useState(false)

  const profileMenuRef = useRef<HTMLDivElement>(null)

  const isMobileMenuOpen = mobileMenuPath === location.pathname
  const isProfileMenuOpen = isAuthenticated && profileMenuPath === location.pathname

  // Close profile popover on outside click or Escape.
  useEffect(() => {
    if (!isProfileMenuOpen) {
      return
    }
    const handlePointerDown = (event: MouseEvent): void => {
      if (
        profileMenuRef.current !== null &&
        event.target instanceof Node &&
        !profileMenuRef.current.contains(event.target)
      ) {
        setProfileMenuPath(null)
      }
    }
    const handleKeyDown = (event: KeyboardEvent): void => {
      if (event.key === 'Escape') {
        event.preventDefault()
        setProfileMenuPath(null)
      }
    }
    window.addEventListener('mousedown', handlePointerDown)
    window.addEventListener('keydown', handleKeyDown)
    return () => {
      window.removeEventListener('mousedown', handlePointerDown)
      window.removeEventListener('keydown', handleKeyDown)
    }
  }, [isProfileMenuOpen])

  // Lock body scroll and close mobile menu on Escape.
  useEffect(() => {
    if (!isMobileMenuOpen) {
      return
    }
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'

    const handleKeyDown = (event: KeyboardEvent): void => {
      if (event.key === 'Escape') {
        event.preventDefault()
        setMobileMenuPath(null)
      }
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => {
      document.body.style.overflow = previousOverflow
      window.removeEventListener('keydown', handleKeyDown)
    }
  }, [isMobileMenuOpen])

  const navContext = useMemo(
    () => ({
      userId: user?.id ?? null,
      capabilities: user?.capabilities ?? [],
      themeMode: mode,
      pathname: location.pathname,
    }),
    [location.pathname, mode, user?.capabilities, user?.id],
  )

  const handleLogout = async (): Promise<void> => {
    setIsLoggingOut(true)
    setProfileMenuPath(null)
    setMobileMenuPath(null)
    try {
      await logoutSession()
      void navigate('/login', { replace: true })
    } finally {
      setIsLoggingOut(false)
    }
  }

  const desktopLinkClass = ({ isActive }: { readonly isActive: boolean }): string =>
    cn(
      'relative inline-flex h-16 items-center gap-2 px-3 text-sm font-medium transition-colors',
      'focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-primary',
      isActive
        ? 'text-foreground after:absolute after:inset-x-2 after:bottom-0 after:h-0.5 after:rounded-full after:bg-primary'
        : 'text-text-muted hover:text-foreground',
    )

  const mobileLinkClass = ({ isActive }: { readonly isActive: boolean }): string =>
    cn(
      'flex items-center gap-3 rounded-sm px-3 py-2.5 text-sm font-medium transition-colors',
      'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
      isActive
        ? 'bg-surface-muted text-foreground'
        : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
    )

  const loginState = location.pathname === '/' ? undefined : { from: location }

  return (
    <>
      <header className="sticky top-0 z-30 border-b border-border bg-surface/95 shadow-sm backdrop-blur-xs">
        <div className="mx-auto flex h-16 max-w-7xl items-center justify-between gap-4 px-4 sm:px-6 lg:px-8">
          {/* Start: Contextual sidebar toggle (when page uses one) + Brand + Primary 3+1 Nav */}
          <div className="flex min-w-0 items-center gap-3 lg:gap-6">
            {hasContextualSidebar && (
              <Button
                variant="ghost"
                size="sm"
                onClick={onToggleContextualSidebar}
                aria-expanded={isContextualSidebarVisible}
                aria-controls="contextual-sidebar"
                aria-label={
                  isContextualSidebarVisible
                    ? t('nav.collapseSidebar')
                    : t('nav.expandSidebar')
                }
                className="hidden shrink-0 px-2 lg:inline-flex"
              >
                {isContextualSidebarVisible ? (
                  <PanelLeftClose className="h-4 w-4" aria-hidden="true" />
                ) : (
                  <PanelLeftOpen className="h-4 w-4" aria-hidden="true" />
                )}
              </Button>
            )}

            <Link
              to="/"
              className="min-w-0 overflow-hidden rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
            >
              <BrandLogo compact subtitle={brandSubtitle} className="max-w-full" />
            </Link>

            <nav
              aria-label={t('nav.mainNavigation')}
              className="hidden items-center gap-1 md:flex"
            >
              {isAuthenticated ? (
                <>
                  <NavLink to="/" end className={desktopLinkClass}>
                    <span>{t('nav.home')}</span>
                  </NavLink>
                  <NavLink to="/dashboard" className={desktopLinkClass}>
                    <span>{t('nav.dashboard')}</span>
                  </NavLink>
                  <NavLink to="/my-courses" className={desktopLinkClass}>
                    <span>{t('nav.myCourses')}</span>
                  </NavLink>
                  {canAccessAdmin && (
                    <NavLink to="/admin" className={desktopLinkClass}>
                      <span>{t('nav.siteAdmin')}</span>
                    </NavLink>
                  )}
                </>
              ) : (
                <>
                  <NavLink to="/" end className={desktopLinkClass}>
                    <span>{t('nav.home')}</span>
                  </NavLink>
                  <NavLink to="/courses" className={desktopLinkClass}>
                    <span>{t('nav.catalog')}</span>
                  </NavLink>
                </>
              )}
            </nav>
          </div>

          {/* End: Edit Mode + Notification Bell + Profile menu (desktop), Sign In + theme toggle for guests, and Mobile Menu */}
          <div className="flex shrink-0 items-center gap-2">
            <EditModeToggle compactOnMobile className="hidden md:inline-flex" />

            {isAuthenticated && <NotificationBell enabled={isAuthenticated} />}

            {isAuthenticated ? (
              <div ref={profileMenuRef} className="relative hidden md:block">
                <button
                  type="button"
                  aria-expanded={isProfileMenuOpen}
                  aria-haspopup="menu"
                  aria-label={t('nav.profileMenu')}
                  onClick={() =>
                    setProfileMenuPath((current) =>
                      current === location.pathname ? null : location.pathname,
                    )
                  }
                  className={cn(
                    'inline-flex h-9 cursor-pointer items-center gap-2 rounded-sm border border-border bg-surface pe-2.5 ps-1.5 text-sm font-medium text-foreground transition-colors hover:bg-surface-muted',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                  )}
                >
                  {user.avatar_url !== undefined ? (
                    <img
                      src={avatarSource(user.avatar_url)}
                      alt=""
                      className="h-6 w-6 shrink-0 rounded-sm object-cover"
                    />
                  ) : (
                    <span
                      aria-hidden="true"
                      className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-sm bg-surface-muted font-display text-xs font-semibold text-primary"
                    >
                      {extractInitials(user.full_name)}
                    </span>
                  )}
                  <span className="hidden max-w-36 truncate lg:inline">{user.full_name}</span>
                  <ChevronDown
                    className={cn(
                      'h-3.5 w-3.5 text-text-muted transition-transform duration-150 motion-reduce:transition-none',
                      isProfileMenuOpen && 'rotate-180',
                    )}
                    aria-hidden="true"
                  />
                </button>

                {isProfileMenuOpen && (
                  <div
                    role="menu"
                    className="absolute end-0 top-full z-40 mt-2 w-64 rounded-md border border-border bg-surface p-2 text-start shadow-popover"
                  >
                    <div className="px-2.5 py-2">
                      <p className="truncate text-sm font-semibold text-foreground">
                        {user.full_name}
                      </p>
                      <p className="truncate text-xs text-text-muted">@{user.username}</p>
                      <p className="mt-1 truncate text-xs font-medium text-primary">
                        {primaryRole}
                      </p>
                    </div>

                    <div className="my-1.5 border-t border-border" />

                    <div className="space-y-0.5">
                      <Link
                        to={ACCOUNT_PROFILE_ROUTE}
                        role="menuitem"
                        onClick={() => setProfileMenuPath(null)}
                        className="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-sm text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                      >
                        <UserRound className="h-4 w-4 text-text-muted" aria-hidden="true" />
                        <span>{t('nav.myProfile')}</span>
                      </Link>
                      <Link
                        to="/dashboard"
                        role="menuitem"
                        onClick={() => setProfileMenuPath(null)}
                        className="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-sm text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                      >
                        <LayoutDashboard className="h-4 w-4 text-text-muted" aria-hidden="true" />
                        <span>{t('nav.dashboard')}</span>
                      </Link>
                      <Link
                        to="/my-courses"
                        role="menuitem"
                        onClick={() => setProfileMenuPath(null)}
                        className="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-sm text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                      >
                        <BookOpen className="h-4 w-4 text-text-muted" aria-hidden="true" />
                        <span>{t('nav.myCourses')}</span>
                      </Link>
                      <Link
                        to={MY_CERTIFICATES_ROUTE}
                        role="menuitem"
                        onClick={() => setProfileMenuPath(null)}
                        className="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-sm text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                      >
                        <Award className="h-4 w-4 text-text-muted" aria-hidden="true" />
                        <span>{t('nav.certificates')}</span>
                      </Link>
                      <Link
                        to="/notifications"
                        role="menuitem"
                        onClick={() => setProfileMenuPath(null)}
                        className="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-sm text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                      >
                        <Bell className="h-4 w-4 text-text-muted" aria-hidden="true" />
                        <span>{t('nav.notifications')}</span>
                      </Link>
                      {canAccessAdmin && (
                        <Link
                          to="/admin"
                          role="menuitem"
                          onClick={() => setProfileMenuPath(null)}
                          className="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-sm text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                        >
                          <Settings className="h-4 w-4 text-text-muted" aria-hidden="true" />
                          <span>{t('nav.siteAdmin')}</span>
                        </Link>
                      )}
                    </div>

                    <div className="my-1.5 border-t border-border" />

                    <button
                      type="button"
                      role="menuitem"
                      onClick={toggleMode}
                      aria-label={mode === 'dark' ? t('nav.switchToLight') : t('nav.switchToDark')}
                      className="flex w-full cursor-pointer items-center gap-2.5 rounded-sm px-2.5 py-2 text-start text-sm text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                    >
                      {mode === 'dark' ? (
                        <Sun className="h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
                      ) : (
                        <Moon className="h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
                      )}
                      <span className="truncate">
                        {mode === 'dark' ? t('nav.switchToLight') : t('nav.switchToDark')}
                      </span>
                    </button>

                    <div className="my-1.5 border-t border-border" />

                    <button
                      type="button"
                      role="menuitem"
                      disabled={isLoggingOut}
                      onClick={() => {
                        void handleLogout()
                      }}
                      className="flex w-full cursor-pointer items-center gap-2.5 rounded-sm px-2.5 py-2 text-start text-sm font-medium text-danger transition-colors hover:bg-danger-soft hover:text-danger-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-not-allowed disabled:opacity-50"
                    >
                      <LogOut className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span>{isLoggingOut ? t('nav.signingOut') : t('nav.signOut')}</span>
                    </button>
                  </div>
                )}
              </div>
            ) : (
              <>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={toggleMode}
                  aria-label={mode === 'dark' ? t('nav.switchToLight') : t('nav.switchToDark')}
                  className="hidden px-2 md:inline-flex"
                >
                  {mode === 'dark' ? (
                    <Sun className="h-4 w-4" aria-hidden="true" />
                  ) : (
                    <Moon className="h-4 w-4" aria-hidden="true" />
                  )}
                </Button>

                <Link
                  to="/login"
                  state={loginState}
                  className={buttonClassName('primary', 'md', 'hidden sm:inline-flex')}
                >
                  <LogIn className="h-4 w-4" aria-hidden="true" />
                  <span>{t('nav.signIn')}</span>
                </Link>
              </>
            )}

            <Button
              variant="ghost"
              size="sm"
              onClick={() =>
                setMobileMenuPath((current) =>
                  current === location.pathname ? null : location.pathname,
                )
              }
              aria-expanded={isMobileMenuOpen}
              aria-controls="mobile-nav-drawer"
              aria-label={isMobileMenuOpen ? t('nav.closeMenu') : t('nav.openMenu')}
              className="px-2 md:hidden"
            >
              {isMobileMenuOpen ? (
                <X className="h-5 w-5" aria-hidden="true" />
              ) : (
                <Menu className="h-5 w-5" aria-hidden="true" />
              )}
            </Button>
          </div>
        </div>
      </header>

      {/* Mobile Navigation Slide-Over Drawer */}
      {isMobileMenuOpen && (
        <div
          className="fixed inset-0 z-50 flex justify-end bg-overlay md:hidden"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) {
              setMobileMenuPath(null)
            }
          }}
        >
          <aside
            id="mobile-nav-drawer"
            role="dialog"
            aria-modal="true"
            aria-label={t('nav.mainNavigation')}
            className="flex h-full w-72 max-w-[86vw] flex-col justify-between border-s border-border bg-surface shadow-popover"
          >
            <div className="flex min-h-0 flex-1 flex-col">
              <div className="flex h-16 shrink-0 items-center justify-between border-b border-border px-4">
                <BrandLogo compact />
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setMobileMenuPath(null)}
                  aria-label={t('nav.closeMenu')}
                  className="px-2"
                >
                  <X className="h-4 w-4" aria-hidden="true" />
                </Button>
              </div>

              {isAuthenticated && (
                <div className="flex items-center gap-3 border-b border-border px-4 py-3.5">
                  {user.avatar_url !== undefined ? (
                    <img
                      src={avatarSource(user.avatar_url)}
                      alt=""
                      className="h-9 w-9 shrink-0 rounded-sm object-cover"
                    />
                  ) : (
                    <span
                      aria-hidden="true"
                      className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-sm bg-surface-muted font-display text-sm font-semibold text-primary"
                    >
                      {extractInitials(user.full_name)}
                    </span>
                  )}
                  <div className="min-w-0">
                    <p className="truncate text-sm font-semibold text-foreground">
                      {user.full_name}
                    </p>
                    <p className="truncate text-xs text-text-muted">@{user.username}</p>
                    <p className="mt-0.5 truncate text-xs font-medium text-primary">
                      {primaryRole}
                    </p>
                  </div>
                </div>
              )}

              <nav
                aria-label={t('nav.mainNavigation')}
                className="flex-1 space-y-1 overflow-y-auto overscroll-contain px-3 py-4"
              >
                {isAuthenticated ? (
                  <>
                    <NavLink
                      to="/"
                      end
                      className={mobileLinkClass}
                      onClick={() => setMobileMenuPath(null)}
                    >
                      <Home className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span>{t('nav.home')}</span>
                    </NavLink>
                    <NavLink
                      to="/dashboard"
                      className={mobileLinkClass}
                      onClick={() => setMobileMenuPath(null)}
                    >
                      <LayoutDashboard className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span>{t('nav.dashboard')}</span>
                    </NavLink>
                    <NavLink
                      to="/my-courses"
                      className={mobileLinkClass}
                      onClick={() => setMobileMenuPath(null)}
                    >
                      <BookOpen className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span>{t('nav.myCourses')}</span>
                    </NavLink>
                    <NavLink
                      to={MY_CERTIFICATES_ROUTE}
                      end
                      className={mobileLinkClass}
                      onClick={() => setMobileMenuPath(null)}
                    >
                      <Award className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span>{t('nav.certificates')}</span>
                    </NavLink>
                    <NavLink
                      to="/notifications"
                      className={mobileLinkClass}
                      onClick={() => setMobileMenuPath(null)}
                    >
                      <Bell className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span>{t('nav.notifications')}</span>
                    </NavLink>
                    <NavLink
                      to={ACCOUNT_PROFILE_ROUTE}
                      className={mobileLinkClass}
                      onClick={() => setMobileMenuPath(null)}
                    >
                      <UserRound className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span>{t('nav.myProfile')}</span>
                    </NavLink>
                    {canAccessAdmin && (
                      <NavLink
                        to="/admin"
                        className={mobileLinkClass}
                        onClick={() => setMobileMenuPath(null)}
                      >
                        <Settings className="h-4 w-4 shrink-0" aria-hidden="true" />
                        <span>{t('nav.siteAdmin')}</span>
                      </NavLink>
                    )}

                    <ExtensionSlot
                      name="app.sidebar.items"
                      context={navContext}
                      className="mt-3 space-y-1 border-t border-border pt-3"
                    />
                  </>
                ) : (
                  <>
                    <NavLink
                      to="/"
                      end
                      className={mobileLinkClass}
                      onClick={() => setMobileMenuPath(null)}
                    >
                      <Home className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span>{t('nav.home')}</span>
                    </NavLink>
                    <NavLink
                      to="/courses"
                      className={mobileLinkClass}
                      onClick={() => setMobileMenuPath(null)}
                    >
                      <BookOpen className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span>{t('nav.catalog')}</span>
                    </NavLink>
                  </>
                )}
              </nav>
            </div>

            <div className="shrink-0 space-y-2.5 border-t border-border px-4 py-4">
              <EditModeToggle fullWidth />

              <Button
                variant="secondary"
                size="sm"
                onClick={toggleMode}
                aria-label={mode === 'dark' ? t('nav.switchToLight') : t('nav.switchToDark')}
                className="w-full justify-between"
              >
                <span>{mode === 'dark' ? t('nav.switchToLight') : t('nav.switchToDark')}</span>
                {mode === 'dark' ? (
                  <Sun className="h-4 w-4 shrink-0" aria-hidden="true" />
                ) : (
                  <Moon className="h-4 w-4 shrink-0" aria-hidden="true" />
                )}
              </Button>

              {isAuthenticated ? (
                <div className="border-t border-border pt-2.5">
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    loading={isLoggingOut}
                    onClick={() => {
                      void handleLogout()
                    }}
                    className="w-full justify-start"
                  >
                    <LogOut className="h-4 w-4" aria-hidden="true" />
                    <span>{isLoggingOut ? t('nav.signingOut') : t('nav.signOut')}</span>
                  </Button>
                </div>
              ) : (
                <Link
                  to="/login"
                  state={loginState}
                  onClick={() => setMobileMenuPath(null)}
                  className={buttonClassName('primary', 'md', 'w-full')}
                >
                  <LogIn className="h-4 w-4" aria-hidden="true" />
                  <span>{t('nav.signIn')}</span>
                </Link>
              )}
            </div>
          </aside>
        </div>
      )}
    </>
  )
}
