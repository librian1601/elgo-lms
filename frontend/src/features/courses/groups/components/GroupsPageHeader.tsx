import { ArrowLeft, ChevronRight } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import type { FormPageCrumb } from '../../../../components/layout/FormPageLayout.tsx'
import { buttonClassName } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'

export interface GroupsPageHeaderProps {
  readonly title: string
  readonly backTo: string
  readonly breadcrumbs: readonly FormPageCrumb[]
  /** Quiet facts under the title. */
  readonly meta?: ReactNode
  readonly actions?: ReactNode
  readonly children?: ReactNode
}

/** The way back, where the page sits, and what it is, for the group screens. */
export function GroupsPageHeader({
  title,
  backTo,
  breadcrumbs,
  meta,
  actions,
  children,
}: GroupsPageHeaderProps) {
  const { t } = useI18n()
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <Link to={backTo} className={buttonClassName('ghost', 'sm', '-ms-2.5 shrink-0')}>
          <ArrowLeft className="h-3.5 w-3.5 rtl:rotate-180" aria-hidden="true" />
          <span>{t('formPage.back')}</span>
        </Link>
        <span aria-hidden="true" className="hidden h-4 w-px bg-border sm:block" />
        <nav aria-label={t('formPage.breadcrumbAria')} className="min-w-0">
          <ol className="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-sm text-text-muted">
            {breadcrumbs.map((crumb, index) => (
              <li key={`${crumb.label}:${index}`} className="flex min-w-0 items-center gap-1.5">
                {index > 0 && (
                  <ChevronRight className="h-3.5 w-3.5 shrink-0 rtl:rotate-180" aria-hidden="true" />
                )}
                {crumb.to !== undefined ? (
                  <Link
                    to={crumb.to}
                    className="truncate rounded-sm underline-offset-4 hover:text-foreground hover:underline"
                  >
                    {crumb.label}
                  </Link>
                ) : (
                  <span aria-current="page" className="truncate text-foreground">
                    {crumb.label}
                  </span>
                )}
              </li>
            ))}
          </ol>
        </nav>
      </div>

      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
        <div className="min-w-0 space-y-1.5">
          <h1 className="font-display text-2xl font-medium tracking-tight break-words text-foreground sm:text-3xl">
            {title}
          </h1>
          {meta !== undefined && (
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-text-muted">
              {meta}
            </div>
          )}
          {children}
        </div>
        {actions !== undefined && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
      </header>
    </div>
  )
}
