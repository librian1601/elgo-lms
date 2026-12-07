import { useMemo, useState } from 'react'
import { NavLink, Outlet, useNavigate } from 'react-router'
import { Button, cn } from '../ui/index.ts'
import { logoutSession, useAuthStore, useHasCapability } from '../../core/auth/index.ts'
import { ExtensionSlot } from '../../core/plugins/index.ts'
import { useTheme } from '../../core/theme/index.ts'

export function AppShell() {
  const navigate = useNavigate()
  const user = useAuthStore((state) => state.user)
  const canReadUsers = useHasCapability('user:read')
  const { mode, toggleMode } = useTheme()

  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
  const [isLoggingOut, setIsLoggingOut] = useState(false)

  const sidebarContext = useMemo(
    () => ({
      userId: user?.id ?? null,
      capabilities: user?.capabilities ?? [],
      themeMode: mode,
    }),
    [mode, user?.capabilities, user?.id],
  )

  const handleLogout = async (): Promise<void> => {
    setIsLoggingOut(true)
    try {
      await logoutSession()
      void navigate('/login', { replace: true })
    } finally {
      setIsLoggingOut(false)
    }
  }

  const navLinkClass = ({ isActive }: { readonly isActive: boolean }): string =>
    cn(
      'flex items-center rounded-sm px-3 py-2 text-sm transition-colors',
      isActive
        ? 'bg-surface-muted font-medium text-foreground'
        : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
    )

  return (
    <div className="flex min-h-screen flex-col bg-bg text-foreground md:flex-row">
      <header className="flex items-center justify-between border-b border-border bg-surface px-4 py-3 md:hidden">
        <div className="flex items-center gap-2.5">
          <span
            aria-hidden="true"
            className="inline-flex h-7 w-7 items-center justify-center rounded-sm bg-primary font-mono text-xs font-medium text-primary-foreground"
          >
            EL
          </span>
          <span className="text-sm font-semibold tracking-tight text-foreground">elgo-lms</span>
        </div>

        <Button
          variant="ghost"
          size="sm"
          aria-expanded={mobileMenuOpen}
          aria-controls="app-sidebar"
          onClick={() => setMobileMenuOpen((open) => !open)}
        >
          {mobileMenuOpen ? 'Close' : 'Menu'}
        </Button>
      </header>

      <aside
        id="app-sidebar"
        className={cn(
          'w-full shrink-0 flex-col justify-between border-b border-border bg-surface md:flex md:w-60 md:border-r md:border-b-0',
          mobileMenuOpen ? 'flex' : 'hidden',
        )}
      >
        <div className="flex flex-col">
          <div className="hidden items-center gap-2.5 border-b border-border px-5 py-4 md:flex">
            <span
              aria-hidden="true"
              className="inline-flex h-7 w-7 items-center justify-center rounded-sm bg-primary font-mono text-xs font-medium text-primary-foreground"
            >
              EL
            </span>
            <div>
              <p className="text-sm font-semibold leading-tight tracking-tight text-foreground">
                elgo-lms
              </p>
              <p className="text-xs text-text-muted">Academic workspace</p>
            </div>
          </div>

          <nav aria-label="Main navigation" className="space-y-1 px-3 py-4">
            <NavLink
              to="/"
              end
              className={navLinkClass}
              onClick={() => setMobileMenuOpen(false)}
            >
              Dashboard
            </NavLink>

            {canReadUsers && (
              <NavLink
                to="/admin/users"
                className={navLinkClass}
                onClick={() => setMobileMenuOpen(false)}
              >
                Users
              </NavLink>
            )}

            <ExtensionSlot
              name="app.sidebar.items"
              context={sidebarContext}
              className="mt-2 space-y-1 border-t border-border pt-2"
            />
          </nav>
        </div>

        <div className="space-y-3 border-t border-border px-4 py-4">
          {user !== null && (
            <div className="min-w-0 space-y-0.5 px-1">
              <p className="truncate text-sm font-medium text-foreground">{user.full_name}</p>
              <p className="truncate font-mono text-xs text-text-muted">@{user.username}</p>
            </div>
          )}

          <div className="flex items-center gap-2">
            <Button
              variant="secondary"
              size="sm"
              onClick={toggleMode}
              aria-label={`Switch to ${mode === 'dark' ? 'light' : 'dark'} theme`}
              className="flex-1"
            >
              {mode === 'dark' ? 'Light mode' : 'Dark mode'}
            </Button>

            <Button
              variant="ghost"
              size="sm"
              loading={isLoggingOut}
              onClick={() => {
                void handleLogout()
              }}
            >
              {isLoggingOut ? 'Signing out…' : 'Sign out'}
            </Button>
          </div>
        </div>
      </aside>

      <main className="min-w-0 flex-1">
        <div className="mx-auto max-w-5xl px-6 py-8 md:px-10 md:py-10">
          <Outlet />
        </div>
      </main>
    </div>
  )
}
