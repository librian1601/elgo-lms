import { MapPin, Pencil, Plus } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { usePortalAgendaQuery } from '../hooks/usePortalQueries.ts'
import type { PortalAgendaItem } from '../types.ts'
import { isAgendaOngoing, localDateKeyOf } from '../utils/portalDraft.ts'
import { NEW_PORTAL_AGENDA_ROUTE, editPortalAgendaRoute } from '../utils/routes.ts'

export interface AgendaListProps {
  readonly limit: number
  /** Links to the forms of the agenda items. */
  readonly editable?: boolean
}

function formatAgendaDateBadge(
  item: PortalAgendaItem,
  formatDate: (value: Date | string, options?: Intl.DateTimeFormatOptions) => string,
  t: (key: TranslationKey, vars?: Record<string, string | number>) => string,
): string {
  const startDate = new Date(item.starts_at)
  const startShort = formatDate(startDate, { day: 'numeric', month: 'short' })
  if (item.ends_at === undefined) {
    return startShort
  }
  const endDate = new Date(item.ends_at)
  if (Number.isNaN(endDate.getTime()) || localDateKeyOf(startDate) === localDateKeyOf(endDate)) {
    return startShort
  }
  const endShort = formatDate(endDate, { day: 'numeric', month: 'short' })
  return t('portal.agenda.dateRange', { start: startShort, end: endShort })
}

/** The upcoming items of the portal agenda. */
export function AgendaList({ limit, editable = false }: AgendaListProps) {
  const { t, locale, formatDate } = useI18n()
  const returnTo = useReturnToState()
  const agendaQuery = usePortalAgendaQuery({ limit, offset: 0, upcoming: true })
  const [renderedAtMs] = useState(() => Date.now())

  if (agendaQuery.isPending) {
    return (
      <div role="status" aria-live="polite" className="divide-y divide-border">
        {Array.from({ length: 3 }, (_, idx) => (
          <div key={idx} className="space-y-1.5 py-3.5 first:pt-1 last:pb-0">
            <div className="h-4 w-3/4 animate-pulse rounded-sm bg-surface-muted" />
            <div className="h-3 w-1/2 animate-pulse rounded-sm bg-surface-muted" />
          </div>
        ))}
        <span className="sr-only">{t('portal.agenda.loading')}</span>
      </div>
    )
  }
  if (agendaQuery.isError) {
    return (
      <ErrorNotice
        message={toFormError(agendaQuery.error, {}, {}, locale).message}
        onRetry={() => void agendaQuery.refetch()}
      />
    )
  }
  const agendaItems = agendaQuery.data.items
  if (agendaItems.length === 0) {
    return (
      <div className="space-y-3 py-6">
        <p className="text-sm font-medium text-foreground">
          {t('portal.agenda.emptyTitle')}
        </p>
        <p className="text-sm text-text-muted">{t('portal.agenda.emptyBody')}</p>
        {editable && (
          <div className="pt-1">
            <Link
              to={NEW_PORTAL_AGENDA_ROUTE}
              state={returnTo}
              className={buttonClassName('primary', 'sm')}
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('portal.admin.createAgenda')}</span>
            </Link>
          </div>
        )}
      </div>
    )
  }
  return (
    <ol className="divide-y divide-border">
      {agendaItems.map((item, index) => {
        const ongoing = isAgendaOngoing(item, renderedAtMs)
        const highlight = ongoing || index === 0
        const dateLabel = formatAgendaDateBadge(item, formatDate, t)

        return (
          <li
            key={item.id}
            className="flex items-start justify-between gap-3 py-3.5 first:pt-1 last:pb-0"
          >
            <div className="min-w-0 flex-1 space-y-1">
              <div className="flex items-start gap-2">
                <p className="text-sm font-medium leading-snug wrap-anywhere text-foreground">
                  {item.title}
                </p>
                {editable && (
                  <Link
                    to={editPortalAgendaRoute(item.id)}
                    state={returnTo}
                    aria-label={t('portal.agenda.editItemAria', { title: item.title })}
                    className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-primary"
                  >
                    <Pencil className="h-3 w-3" aria-hidden="true" />
                  </Link>
                )}
              </div>
              {item.location !== '' && (
                <p className="flex items-center gap-1 text-xs text-text-muted">
                  <MapPin className="h-3 w-3 shrink-0" aria-hidden="true" />
                  <span className="truncate">{item.location}</span>
                </p>
              )}
              {item.description !== '' && (
                <p className="line-clamp-2 text-xs leading-relaxed text-text-muted">
                  {item.description}
                </p>
              )}
            </div>
            <div className="flex shrink-0 flex-col items-end gap-1">
              <time
                dateTime={item.starts_at}
                className={
                  highlight
                    ? 'rounded-sm bg-accent-soft px-2 py-0.5 text-xs font-medium text-accent-foreground'
                    : 'text-xs text-text-muted'
                }
              >
                {dateLabel}
              </time>
              {ongoing && (
                <span className="text-xs font-medium text-accent-foreground">
                  {t('portal.agenda.ongoingLabel')}
                </span>
              )}
            </div>
          </li>
        )
      })}
    </ol>
  )
}
