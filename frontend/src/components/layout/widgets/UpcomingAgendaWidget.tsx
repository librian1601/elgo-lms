import { useState } from 'react'
import { useI18n } from '../../../core/i18n/index.ts'
import type { WidgetComponentProps } from '../../../core/widgets/widgetRegistry.ts'
import { usePortalAgendaQuery } from '../../../features/portal/hooks/usePortalQueries.ts'
import { isAgendaOngoing } from '../../../features/portal/utils/portalDraft.ts'

const WIDGET_AGENDA_PARAMS = { limit: 5, offset: 0, upcoming: true } as const

export function UpcomingAgendaWidget(_props: WidgetComponentProps) {
  const { t, formatDate } = useI18n()
  const agendaQuery = usePortalAgendaQuery(WIDGET_AGENDA_PARAMS)
  const [renderedAtMs] = useState(() => Date.now())

  if (agendaQuery.isPending) {
    return (
      <p aria-live="polite" className="text-xs text-text-muted">
        {t('portal.agenda.loading')}
      </p>
    )
  }

  if (agendaQuery.isError) {
    return (
      <div className="space-y-1.5 text-xs text-text-muted">
        <p>{t('portal.agenda.emptyWidget')}</p>
        <button
          type="button"
          onClick={() => void agendaQuery.refetch()}
          className="cursor-pointer font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-primary"
        >
          {t('common.retry')}
        </button>
      </div>
    )
  }

  const items = agendaQuery.data.items
  if (items.length === 0) {
    return <p className="text-xs text-text-muted">{t('portal.agenda.emptyWidget')}</p>
  }

  return (
    <ol className="divide-y divide-border">
      {items.map((item, index) => {
        const highlight = isAgendaOngoing(item, renderedAtMs) || index === 0
        const subtitle = item.location !== '' ? item.location : item.description

        return (
          <li
            key={item.id}
            className="flex items-start justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
          >
            <div className="flex min-w-0 items-start gap-2.5">
              <span
                aria-hidden="true"
                className={
                  highlight
                    ? 'mt-1.5 h-2 w-2 shrink-0 rounded-full bg-accent'
                    : 'mt-1.5 h-2 w-2 shrink-0 rounded-full bg-border'
                }
              />
              <div className="min-w-0">
                <p className="text-sm font-medium leading-snug wrap-anywhere text-foreground">
                  {item.title}
                </p>
                {subtitle !== '' && (
                  <p className="line-clamp-1 text-xs text-text-muted">{subtitle}</p>
                )}
              </div>
            </div>
            <time
              dateTime={item.starts_at}
              className={
                highlight
                  ? 'shrink-0 rounded-sm bg-accent-soft px-1.5 py-0.5 text-xs font-medium text-accent-foreground'
                  : 'shrink-0 text-xs text-text-muted'
              }
            >
              {formatDate(item.starts_at, { day: 'numeric', month: 'short' })}
            </time>
          </li>
        )
      })}
    </ol>
  )
}
