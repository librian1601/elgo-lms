import { ArrowRight } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { WidgetComponentProps } from '../../../core/widgets/widgetRegistry.ts'
import { useCalendarEventsQuery } from '../../../features/calendar/hooks/useCalendarQueries.ts'
import { upcomingWindowRange } from '../../../features/calendar/utils/calendarUtils.ts'
import { resolveSafeInternalLink } from '../../../features/notifications/utils/notificationUtils.ts'
import { usePortalAgendaQuery } from '../../../features/portal/hooks/usePortalQueries.ts'
import { isAgendaOngoing } from '../../../features/portal/utils/portalDraft.ts'

const WIDGET_AGENDA_PARAMS = { limit: 5, offset: 0, upcoming: true } as const

export function UpcomingAgendaWidget({ onNavigate }: WidgetComponentProps) {
  const { t, formatDate } = useI18n()
  const status = useAuthStore((state) => state.status)
  const isAuthenticated = status === 'authenticated'
  const [renderedAtMs] = useState(() => Date.now())
  const upcomingRange = useMemo(() => upcomingWindowRange(45), [])

  const calendarQuery = useCalendarEventsQuery(upcomingRange, isAuthenticated)
  const agendaQuery = usePortalAgendaQuery(WIDGET_AGENDA_PARAMS, !isAuthenticated)

  if (isAuthenticated) {
    if (calendarQuery.isPending) {
      return (
        <p aria-live="polite" className="text-xs text-text-muted">
          {t('portal.agenda.loading')}
        </p>
      )
    }

    if (calendarQuery.isError) {
      return (
        <div className="space-y-2 text-xs text-text-muted">
          <p>{t('portal.agenda.emptyWidget')}</p>
          <div className="flex flex-wrap items-center gap-3">
            <button
              type="button"
              onClick={() => void calendarQuery.refetch()}
              className="cursor-pointer font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-primary"
            >
              {t('common.retry')}
            </button>
            <Link
              to="/calendar"
              onClick={onNavigate}
              className="inline-flex items-center gap-1 font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-primary"
            >
              <span>{t('calendar.openCalendar')}</span>
              <ArrowRight className="h-3 w-3" aria-hidden="true" />
            </Link>
          </div>
        </div>
      )
    }

    const upcomingItems = calendarQuery.data.items
      .filter((item) => {
        const endTs = Date.parse(item.ends_at ?? item.starts_at)
        return Number.isNaN(endTs) || endTs >= renderedAtMs
      })
      .slice(0, 5)

    if (upcomingItems.length === 0) {
      return (
        <div className="space-y-2 text-xs text-text-muted">
          <p>{t('portal.agenda.emptyWidget')}</p>
          <Link
            to="/calendar"
            onClick={onNavigate}
            className="inline-flex items-center gap-1 font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-primary"
          >
            <span>{t('calendar.openCalendar')}</span>
            <ArrowRight className="h-3 w-3" aria-hidden="true" />
          </Link>
        </div>
      )
    }

    return (
      <div className="space-y-3">
        <ol className="divide-y divide-border">
          {upcomingItems.map((item, index) => {
            const highlight = index === 0
            const subtitle = item.course_title ?? item.description
            const safeLink = resolveSafeInternalLink(item.link_url)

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
                    {safeLink !== null ? (
                      <Link
                        to={safeLink}
                        onClick={onNavigate}
                        className="block text-sm font-medium leading-snug wrap-anywhere text-foreground underline-offset-4 hover:text-primary hover:underline"
                      >
                        {item.title}
                      </Link>
                    ) : (
                      <p className="text-sm font-medium leading-snug wrap-anywhere text-foreground">
                        {item.title}
                      </p>
                    )}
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
        <Link
          to="/calendar"
          onClick={onNavigate}
          className="inline-flex items-center gap-1 text-xs font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-primary"
        >
          <span>{t('calendar.openCalendar')}</span>
          <ArrowRight className="h-3 w-3" aria-hidden="true" />
        </Link>
      </div>
    )
  }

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
