import { Link } from 'react-router'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import type { AdminNavPage, AdminSectionId } from '../navigation/adminNav.ts'
import { useAdminNav } from '../navigation/useAdminNav.ts'

function PageCard({ page }: { readonly page: AdminNavPage }) {
  const { t } = useI18n()
  const Icon = page.icon
  const label = t(page.labelKey)

  return (
    <li className="group relative flex flex-col gap-5 rounded-md border border-border bg-surface p-5 shadow-card transition-[box-shadow,border-color] duration-150 hover:border-primary/40 hover:shadow-card-hover motion-reduce:transition-none sm:p-6">
      <div className="flex items-start gap-4">
        <span
          aria-hidden="true"
          className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-sm bg-accent-soft text-accent-foreground"
        >
          <Icon className="h-5 w-5" />
        </span>
        <div className="min-w-0 space-y-1">
          <h2 className="font-display text-lg leading-snug font-medium tracking-tight text-foreground">
            {/* The link covers the card; the links to its parts sit above it. */}
            <Link
              to={page.path}
              className="rounded-sm after:absolute after:inset-0 group-hover:text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
            >
              {label}
            </Link>
          </h2>
          <p className="text-sm leading-relaxed text-text-muted">{t(page.descriptionKey)}</p>
        </div>
      </div>

      {page.tabs !== undefined && (
        <nav
          aria-label={t('admin.page.partsAria', { page: label })}
          className="mt-auto flex flex-wrap gap-x-5 gap-y-2 border-t border-border pt-4"
        >
          {page.tabs.map((tab) => (
            <Link
              key={tab.id}
              to={tab.path}
              className="relative z-10 rounded-sm text-sm font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
            >
              {t(tab.labelKey)}
            </Link>
          ))}
        </nav>
      )}
    </li>
  )
}

/** A sidebar section's landing page: the pages in it that the user may open. */
export function AdminSectionPage({ sectionId }: { readonly sectionId: AdminSectionId }) {
  const { t } = useI18n()
  const section = useAdminNav().find((candidate) => candidate.id === sectionId)

  // The route guard has already refused a user without any page here.
  if (section === undefined) {
    return null
  }

  return (
    <div className="space-y-6">
      <header className="space-y-1 border-b border-border pb-5">
        <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
          {t(section.labelKey)}
        </h1>
        <p className="max-w-2xl text-sm text-text-muted">{t(section.descriptionKey)}</p>
      </header>

      <ul className="grid grid-cols-1 gap-5 md:grid-cols-2">
        {section.pages.map((page) => (
          <PageCard key={page.id} page={page} />
        ))}
      </ul>

      <ExtensionSlot
        name="admin.section.pages"
        context={{ sectionId }}
        className="grid grid-cols-1 gap-5 md:grid-cols-2"
      />
    </div>
  )
}
