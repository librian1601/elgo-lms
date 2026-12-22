import { Outlet, useLocation } from 'react-router'
import { LinkTabs } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { resolveAdminTrail } from '../navigation/adminNav.ts'

/** The title and tabs of a registry page with `tabs`; each tab is a child route. */
export function AdminTabbedPage() {
  const { pathname } = useLocation()
  const { t } = useI18n()
  const trail = resolveAdminTrail(pathname)
  const page = trail?.page ?? null

  if (page === null || page.tabs === undefined) {
    return <Outlet />
  }

  const label = t(page.labelKey)
  const activeId = trail?.tab?.id

  return (
    <div className="space-y-6">
      <div className="space-y-4">
        <header className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {label}
          </h1>
          <p className="max-w-2xl text-sm text-text-muted">{t(page.descriptionKey)}</p>
        </header>
        <LinkTabs
          ariaLabel={t('admin.page.partsAria', { page: label })}
          tabs={page.tabs.map((tab) => ({ id: tab.id, to: tab.path, label: t(tab.labelKey) }))}
          activeId={activeId}
        >
          <ExtensionSlot
            name="admin.page.tabs"
            context={{ pageId: page.id, activeTab: activeId ?? null }}
            className="contents"
          />
        </LinkTabs>
      </div>
      <Outlet />
    </div>
  )
}
