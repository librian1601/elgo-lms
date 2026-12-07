import type { WidgetComponentProps } from '../../../core/widgets/widgetRegistry.ts'

interface AgendaItem {
  readonly id: string
  readonly dateIso: string
  readonly title: string
  readonly detail: string
  readonly upcoming?: boolean
}

const SHORT_DATE_FORMATTER = new Intl.DateTimeFormat('en-US', {
  day: 'numeric',
  month: 'short',
})

const AGENDA_ITEMS: readonly AgendaItem[] = [
  {
    id: 'reading-week',
    dateIso: '2026-12-07',
    title: 'Reading week & consultation',
    detail: 'Week 14 active session',
    upcoming: true,
  },
  {
    id: 'final-assignments',
    dateIso: '2026-12-11',
    title: 'Final assignment window',
    detail: 'Closes at 23:59 local time',
  },
  {
    id: 'exam-period',
    dateIso: '2026-12-14',
    title: 'Realtime examination period',
    detail: 'Check course schedule for room times',
  },
]

function formatShortDate(dateIso: string): string {
  const parsed = new Date(`${dateIso}T00:00:00`)
  if (Number.isNaN(parsed.getTime())) {
    return dateIso
  }
  return SHORT_DATE_FORMATTER.format(parsed)
}

export function UpcomingAgendaWidget(_props: WidgetComponentProps) {
  return (
    <ol className="divide-y divide-border">
      {AGENDA_ITEMS.map((item) => (
        <li
          key={item.id}
          className="flex items-start justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
        >
          <div className="flex min-w-0 items-start gap-2.5">
            <span
              aria-hidden="true"
              className={
                item.upcoming
                  ? 'mt-1.5 h-2 w-2 shrink-0 rounded-full bg-accent'
                  : 'mt-1.5 h-2 w-2 shrink-0 rounded-full bg-border'
              }
            />
            <div className="min-w-0">
              <p className="text-sm font-medium leading-snug text-foreground">{item.title}</p>
              <p className="text-xs text-text-muted">{item.detail}</p>
            </div>
          </div>
          <time
            dateTime={item.dateIso}
            className={
              item.upcoming
                ? 'shrink-0 rounded-sm bg-accent-soft px-1.5 py-0.5 text-xs font-medium text-accent-foreground'
                : 'shrink-0 text-xs text-text-muted'
            }
          >
            {formatShortDate(item.dateIso)}
          </time>
        </li>
      ))}
    </ol>
  )
}
