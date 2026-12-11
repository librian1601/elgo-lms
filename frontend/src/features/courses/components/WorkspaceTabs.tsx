import { Link } from 'react-router'
import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'

export interface WorkspaceTab {
  readonly id: string
  readonly label: string
}

export interface WorkspaceTabsProps {
  readonly courseId: string
  readonly tabs: readonly WorkspaceTab[]
  readonly activeTab: string
}

/**
 * Tabs are links to ?tab=<id>. A plugin adds a link to the `course.tabs` slot
 * and renders its content in `course.tabs.panel`.
 */
export function WorkspaceTabs({ courseId, tabs, activeTab }: WorkspaceTabsProps) {
  const { t } = useI18n()

  return (
    <nav
      aria-label={t('course.tabsAria')}
      className="flex gap-6 overflow-x-auto shadow-[inset_0_-1px_0_var(--color-border)]"
    >
      {tabs.map((tab) => (
        <Link
          key={tab.id}
          to={{ search: tab.id === 'sections' ? '' : `?tab=${tab.id}` }}
          replace
          aria-current={activeTab === tab.id ? 'page' : undefined}
          className={cn(
            'shrink-0 border-b-2 py-2.5 text-sm font-medium transition-colors',
            'focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary',
            activeTab === tab.id
              ? 'border-primary text-foreground'
              : 'border-transparent text-text-muted hover:text-foreground',
          )}
        >
          {tab.label}
        </Link>
      ))}
      <ExtensionSlot name="course.tabs" context={{ courseId, activeTab }} className="contents" />
    </nav>
  )
}
