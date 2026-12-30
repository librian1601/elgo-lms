import { PanelLeftOpen, X } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { Outlet, useLocation } from 'react-router'
import { useHasCapability } from '../../core/auth/index.ts'
import { useI18n } from '../../core/i18n/index.ts'
import { useMediaQuery, useUiStore } from '../../core/ui/index.ts'
import { Button, cn } from '../ui/index.ts'
import { ContextualSidebarContext } from './contextualSidebarContext.ts'
import type { ContextualSidebarConfig } from './contextualSidebarContext.ts'
import { LegalLinks } from '../../features/legal/components/LegalLinks.tsx'
import { HOMEPAGE_BUILDER_ROUTE } from '../../features/portal/utils/routes.ts'
import { SourceAttribution } from './SourceAttribution.tsx'
import { TopNavBar } from './TopNavBar.tsx'

export interface AppShellProps {
  /** Optional contextual sidebar supplied directly as a prop (or registered via useContextualSidebar). */
  readonly contextualSidebar?: ContextualSidebarConfig
}

function isWideRoute(pathname: string): boolean {
  return (
    pathname.startsWith('/admin') ||
    pathname.startsWith('/my-courses') ||
    pathname.startsWith('/calendar')
  )
}

export function AppShell({ contextualSidebar }: AppShellProps) {
  const location = useLocation()
  const { t } = useI18n()

  const sidebarCollapsed = useUiStore((state) => state.sidebarCollapsed)
  const toggleSidebarCollapsed = useUiStore((state) => state.toggleSidebarCollapsed)
  const isDesktop = useMediaQuery('(min-width: 1024px)')

  const [registeredSidebar, setRegisteredSidebar] = useState<ContextualSidebarConfig | null>(null)
  const [mobileSidebarPath, setMobileSidebarPath] = useState<string | null>(null)

  const setSidebar = useCallback((config: ContextualSidebarConfig | null) => {
    setRegisteredSidebar(config)
  }, [])

  const contextValue = useMemo(() => ({ setSidebar }), [setSidebar])

  const activeSidebar = contextualSidebar ?? registeredSidebar
  const hasContextualSidebar = activeSidebar !== null
  const isHomeFullBleed = location.pathname === '/'
  const canUseBuilder = useHasCapability('system:manage')
  const isFullBleed =
    isHomeFullBleed || (canUseBuilder && location.pathname === HOMEPAGE_BUILDER_ROUTE)
  const wideLayout = isWideRoute(location.pathname)

  const isDesktopSidebarOpen = hasContextualSidebar && isDesktop && !sidebarCollapsed
  const isMobileSidebarOpen =
    hasContextualSidebar && !isDesktop && mobileSidebarPath === location.pathname
  const isContextualSidebarVisible = isDesktop ? isDesktopSidebarOpen : isMobileSidebarOpen

  useEffect(() => {
    if (!isMobileSidebarOpen) {
      return
    }
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'

    const handleKeyDown = (event: KeyboardEvent): void => {
      if (event.key === 'Escape') {
        event.preventDefault()
        setMobileSidebarPath(null)
      }
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => {
      document.body.style.overflow = previousOverflow
      window.removeEventListener('keydown', handleKeyDown)
    }
  }, [isMobileSidebarOpen])

  const handleToggleContextualSidebar = useCallback(() => {
    if (isDesktop) {
      toggleSidebarCollapsed()
      return
    }
    setMobileSidebarPath((current) =>
      current === location.pathname ? null : location.pathname,
    )
  }, [isDesktop, location.pathname, toggleSidebarCollapsed])

  const closeMobileSidebar = useCallback(() => {
    setMobileSidebarPath(null)
  }, [])

  return (
    <ContextualSidebarContext.Provider value={contextValue}>
      <div className="flex min-h-screen flex-col bg-bg text-foreground">
        <a
          href="#app-main"
          className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:start-3 focus:z-50 focus:rounded-sm focus:bg-primary focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground"
        >
          {t('common.skipToContent')}
        </a>

        <TopNavBar
          hasContextualSidebar={hasContextualSidebar}
          isContextualSidebarVisible={isContextualSidebarVisible}
          onToggleContextualSidebar={handleToggleContextualSidebar}
        />

        {/* Mobile contextual bar so section navigation is immediately discoverable */}
        {hasContextualSidebar && (
          <div className="flex items-center justify-between gap-3 border-b border-border bg-surface px-4 py-2.5 lg:hidden">
            <div className="min-w-0">
              <p className="truncate text-sm font-semibold text-foreground">
                {activeSidebar.title}
              </p>
              {activeSidebar.subtitle !== undefined && (
                <p className="truncate text-xs text-text-muted">{activeSidebar.subtitle}</p>
              )}
            </div>
            <Button
              variant="secondary"
              size="sm"
              onClick={handleToggleContextualSidebar}
              aria-expanded={isMobileSidebarOpen}
              aria-controls="contextual-sidebar"
            >
              <PanelLeftOpen className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('nav.openSectionMenu')}</span>
            </Button>
          </div>
        )}

        <div className="flex min-h-0 flex-1">
          {/* Desktop Contextual Sidebar (>= 1024px) — ONLY rendered on pages that register one */}
          {hasContextualSidebar && (
            <aside
              id={isDesktop ? 'contextual-sidebar' : undefined}
              aria-label={activeSidebar.ariaLabel}
              aria-hidden={!isDesktopSidebarOpen}
              inert={!isDesktopSidebarOpen}
              className={cn(
                'hidden shrink-0 overflow-hidden bg-surface transition-[width] duration-200 ease-out motion-reduce:transition-none lg:sticky lg:top-16 lg:block lg:h-[calc(100vh-4rem)]',
                isDesktopSidebarOpen ? 'w-64 border-e border-border' : 'w-0 border-e-0',
              )}
            >
              <div className="flex h-full w-64 flex-col">
                <div className="shrink-0 border-b border-border px-5 py-4">
                  <p className="truncate font-display text-base font-semibold tracking-tight text-foreground">
                    {activeSidebar.title}
                  </p>
                  {activeSidebar.subtitle !== undefined && (
                    <p className="mt-0.5 truncate text-xs text-text-muted">
                      {activeSidebar.subtitle}
                    </p>
                  )}
                </div>
                <div className="flex-1 overflow-y-auto overscroll-contain px-3 py-4">
                  {activeSidebar.render({ onNavigate: closeMobileSidebar })}
                </div>
              </div>
            </aside>
          )}

          {/* Mobile / Tablet Contextual Sidebar Drawer (< 1024px) */}
          {isMobileSidebarOpen && activeSidebar !== null && (
            <div
              className="fixed inset-0 z-50 flex bg-overlay lg:hidden"
              onMouseDown={(event) => {
                if (event.target === event.currentTarget) {
                  setMobileSidebarPath(null)
                }
              }}
            >
              <aside
                id="contextual-sidebar"
                role="dialog"
                aria-modal="true"
                aria-label={activeSidebar.ariaLabel}
                className="flex h-full w-72 max-w-[85vw] flex-col border-e border-border bg-surface shadow-popover"
              >
                <div className="flex shrink-0 items-center justify-between gap-2 border-b border-border px-4 py-3.5">
                  <div className="min-w-0">
                    <p className="truncate font-display text-base font-semibold text-foreground">
                      {activeSidebar.title}
                    </p>
                    {activeSidebar.subtitle !== undefined && (
                      <p className="truncate text-xs text-text-muted">{activeSidebar.subtitle}</p>
                    )}
                  </div>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={closeMobileSidebar}
                    aria-label={t('nav.closeSectionMenu')}
                    className="shrink-0 px-2"
                  >
                    <X className="h-4 w-4" aria-hidden="true" />
                  </Button>
                </div>
                <div className="flex-1 overflow-y-auto overscroll-contain px-3 py-4">
                  {activeSidebar.render({ onNavigate: closeMobileSidebar })}
                </div>
              </aside>
            </div>
          )}

          {/* Main Workspace Area */}
          <div className="flex min-w-0 flex-1 flex-col">
            <main
              id="app-main"
              className={cn('min-w-0 flex-1', isFullBleed && 'flex flex-col')}
            >
              {isFullBleed ? (
                <Outlet />
              ) : (
                <div
                  className={cn(
                    'mx-auto w-full px-5 py-7 sm:px-8 sm:py-9',
                    wideLayout ? 'max-w-6xl' : 'max-w-5xl',
                  )}
                >
                  <Outlet />
                </div>
              )}
            </main>

            {!isHomeFullBleed && (
              <footer className="mt-auto border-t border-border px-5 py-3.5 sm:px-8">
                <div
                  className={cn(
                    'mx-auto flex w-full flex-wrap items-center justify-between gap-x-4 gap-y-2 text-xs text-text-muted',
                    wideLayout ? 'max-w-6xl' : 'max-w-5xl',
                  )}
                >
                  <LegalLinks />
                  <SourceAttribution />
                </div>
              </footer>
            )}
          </div>
        </div>
      </div>
    </ContextualSidebarContext.Provider>
  )
}
