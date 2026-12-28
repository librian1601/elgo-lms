import { ArrowLeft, Moon, Sun } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { BrandLogo } from '../../../components/layout/BrandLogo.tsx'
import { Button, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import { LegalLinks } from '../../legal/components/LegalLinks.tsx'

export interface AuthPageLayoutProps {
  readonly title: string
  readonly description?: string
  /** `md` leaves room for two fields side by side. */
  readonly size?: 'sm' | 'md'
  readonly children: ReactNode
}

/** The frame of the public account pages: sign-in, registration and email verification. */
export function AuthPageLayout({ title, description, size = 'sm', children }: AuthPageLayoutProps) {
  const { mode, toggleMode, theme } = useTheme()
  const { t } = useI18n()

  return (
    <div className="flex min-h-screen flex-col bg-bg text-foreground">
      <header className="flex items-center justify-between border-b border-border bg-surface/95 px-6 py-3.5 shadow-sm">
        <Link
          to="/"
          className="rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <BrandLogo compact subtitle={theme.institution_tagline?.trim() || undefined} />
        </Link>

        <div className="flex items-center gap-2">
          <Link
            to="/"
            className="inline-flex h-8 items-center gap-1.5 rounded-sm px-2.5 text-xs font-medium text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('auth.backToPortal')}</span>
          </Link>

          <Button
            variant="ghost"
            size="sm"
            onClick={toggleMode}
            aria-label={mode === 'dark' ? t('nav.switchToLight') : t('nav.switchToDark')}
          >
            {mode === 'dark' ? (
              <Sun className="h-4 w-4" aria-hidden="true" />
            ) : (
              <Moon className="h-4 w-4" aria-hidden="true" />
            )}
            <span className="hidden sm:inline">
              {mode === 'dark' ? t('nav.lightMode') : t('nav.darkMode')}
            </span>
          </Button>
        </div>
      </header>

      <main className="flex flex-1 items-center justify-center px-6 py-12">
        <div
          className={cn(
            'w-full rounded-md border border-border bg-surface p-8 shadow-card',
            size === 'sm' ? 'max-w-sm' : 'max-w-lg',
          )}
        >
          <div className="space-y-1.5 border-b border-border pb-5">
            <h1 className="font-display text-2xl font-medium tracking-tight text-foreground">
              {title}
            </h1>
            {description !== undefined && (
              <p className="text-sm text-text-muted">{description}</p>
            )}
          </div>
          <div className="mt-6">{children}</div>
        </div>
      </main>

      <footer className="border-t border-border px-6 py-3.5 text-center text-xs text-text-muted">
        <LegalLinks className="justify-center" />
      </footer>
    </div>
  )
}
