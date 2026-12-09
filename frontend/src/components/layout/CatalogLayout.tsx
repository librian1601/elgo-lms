import { LogIn, Moon, Sun } from 'lucide-react'
import { Link, Outlet, useLocation } from 'react-router'
import { useAuthStore } from '../../core/auth/index.ts'
import { useTheme } from '../../core/theme/index.ts'
import { Button, buttonClassName } from '../ui/index.ts'
import { AppShell } from './AppShell.tsx'
import { BrandLogo } from './BrandLogo.tsx'

/** The light editorial frame visitors see. */
function PublicFrame() {
  const location = useLocation()
  const { mode, toggleMode, theme } = useTheme()
  const institutionTagline = theme.institution_tagline?.trim() || 'Portal e-learning akademik'

  return (
    <div className="flex min-h-screen flex-col bg-bg text-foreground">
      <a
        href="#catalog-main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-sm focus:bg-primary focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground"
      >
        Lewati ke konten utama
      </a>
      <header className="border-b border-border">
        <div className="mx-auto flex h-16 max-w-4xl items-center justify-between gap-4 px-5 sm:px-8">
          <Link
            to="/"
            className="min-w-0 rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <BrandLogo compact subtitle={institutionTagline} />
          </Link>
          <div className="flex shrink-0 items-center gap-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={toggleMode}
              aria-label={mode === 'dark' ? 'Beralih ke mode terang' : 'Beralih ke mode gelap'}
            >
              {mode === 'dark' ? (
                <Sun className="h-4 w-4" aria-hidden="true" />
              ) : (
                <Moon className="h-4 w-4" aria-hidden="true" />
              )}
            </Button>
            <Link to="/login" state={{ from: location }} className={buttonClassName('primary')}>
              <LogIn className="h-4 w-4" aria-hidden="true" />
              <span>Masuk</span>
            </Link>
          </div>
        </div>
      </header>
      <main id="catalog-main" className="mx-auto w-full max-w-4xl flex-1 px-5 py-8 sm:px-8 sm:py-10">
        <Outlet />
      </main>
    </div>
  )
}

/** Pages open to everyone: the workspace shell for users, a light frame otherwise. */
export function CatalogLayout() {
  const status = useAuthStore((state) => state.status)

  if (status === 'booting') {
    return (
      <div className="flex min-h-screen items-center justify-center bg-bg px-6 text-foreground">
        <p className="text-sm text-text-muted">Memulihkan sesi…</p>
      </div>
    )
  }

  return status === 'authenticated' ? <AppShell /> : <PublicFrame />
}
