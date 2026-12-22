import { useMemo } from 'react'
import { Link, Outlet, useLocation } from 'react-router'
import { Breadcrumbs } from '../../../components/layout/Breadcrumbs.tsx'
import { useContextualSidebar } from '../../../components/layout/contextualSidebarContext.ts'
import type { ContextualSidebarConfig } from '../../../components/layout/contextualSidebarContext.ts'
import { cn } from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import { canOpenAdminPage, resolveAdminTrail } from '../navigation/adminNav.ts'
import type { AdminNavSection, AdminTrail } from '../navigation/adminNav.ts'
import { useAdminNav } from '../navigation/useAdminNav.ts'

interface SectionLinkProps {
  readonly section: AdminNavSection
  /** The page shown is the section's landing page, or one of the pages in it. */
  readonly active: boolean
  readonly current: boolean
  readonly onNavigate: () => void
}

function SectionLink({ section, active, current, onNavigate }: SectionLinkProps) {
  const { t } = useI18n()
  const Icon = section.icon
  return (
    <Link
      to={section.path}
      onClick={onNavigate}
      aria-current={current ? 'page' : active ? 'true' : undefined}
      className={cn(
        'flex items-center gap-3 rounded-sm px-3 py-2.5 text-sm transition-colors',
        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
        active
          ? 'bg-surface-muted font-medium text-foreground'
          : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
      )}
    >
      <Icon className="h-4 w-4 shrink-0" aria-hidden="true" />
      <span>{t(section.labelKey)}</span>
    </Link>
  )
}

/**
 * The trail above a page. A section's landing page needs none, and a screen
 * below a page, such as a form, shows its own next to its Back link.
 */
function PageTrail({ trail }: { readonly trail: AdminTrail }) {
  const { t } = useI18n()
  const last = trail.crumbs.length - 1
  return (
    <Breadcrumbs
      items={trail.crumbs.map((crumb, index) =>
        index === last
          ? { label: t(crumb.labelKey) }
          : { label: t(crumb.labelKey), to: crumb.path },
      )}
    />
  )
}

export function AdminLayout() {
  const { pathname } = useLocation()
  const user = useAuthStore((state) => state.user)
  const { mode } = useTheme()
  const { t } = useI18n()

  const sections = useAdminNav()
  const trail = useMemo(() => resolveAdminTrail(pathname), [pathname])

  const slotContext = useMemo(
    () => ({
      section: 'site-administration',
      pathname,
      userId: user?.id ?? null,
      capabilities: user?.capabilities ?? [],
      themeMode: mode,
    }),
    [mode, pathname, user?.capabilities, user?.id],
  )

  const sidebarConfig = useMemo<ContextualSidebarConfig>(
    () => ({
      id: 'site-administration',
      title: t('admin.hubTitle'),
      subtitle: t('admin.hubSubtitle'),
      ariaLabel: t('admin.hubTitle'),
      render: ({ onNavigate }) => (
        <nav aria-label={t('admin.hubTitle')} className="space-y-1.5">
          {sections.map((section) => {
            const active = trail?.section.id === section.id
            return (
              <SectionLink
                key={section.id}
                section={section}
                active={active}
                current={active && trail.page === null}
                onNavigate={onNavigate}
              />
            )
          })}
          <ExtensionSlot
            name="admin.sidebar.items"
            context={slotContext}
            className="mt-3 space-y-1 border-t border-border pt-3"
          />
        </nav>
      ),
    }),
    [sections, slotContext, t, trail],
  )

  useContextualSidebar(sections.length > 0 ? sidebarConfig : null)

  const page = trail?.page ?? null
  const showTrail =
    trail !== null &&
    trail.isExact &&
    page !== null &&
    canOpenAdminPage(page, user?.capabilities ?? [])

  return (
    <div className="space-y-5">
      {showTrail && <PageTrail trail={trail} />}
      <Outlet />
    </div>
  )
}
