import { ChevronRight } from 'lucide-react'
import { Link } from 'react-router'
import { useI18n } from '../../core/i18n/index.ts'
import type { BreadcrumbItem } from './breadcrumbItem.ts'

export function Breadcrumbs({ items }: { readonly items: readonly BreadcrumbItem[] }) {
  const { t } = useI18n()
  return (
    <nav aria-label={t('formPage.breadcrumbAria')} className="min-w-0">
      <ol className="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-sm text-text-muted">
        {items.map((item, index) => (
          <li key={`${index}-${item.label}`} className="flex min-w-0 items-center gap-1.5">
            {index > 0 && (
              <ChevronRight
                className="h-3.5 w-3.5 shrink-0 text-text-muted rtl:rotate-180"
                aria-hidden="true"
              />
            )}
            {item.to !== undefined ? (
              <Link
                to={item.to}
                className="block max-w-56 truncate rounded-sm underline-offset-4 transition-colors hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
              >
                {item.label}
              </Link>
            ) : (
              <span aria-current="page" className="block max-w-64 truncate text-foreground">
                {item.label}
              </span>
            )}
          </li>
        ))}
      </ol>
    </nav>
  )
}
