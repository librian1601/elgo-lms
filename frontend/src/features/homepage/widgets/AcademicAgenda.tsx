import { CalendarDays } from 'lucide-react'
import { useId } from 'react'
import { AcademicTermBadge } from '../../../components/layout/AcademicTermBadge.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { AgendaList } from '../../portal/components/AgendaList.tsx'
import type { WidgetProps } from '../types.ts'

/** A date without a time, read in the time zone of the visitor. */
function localDay(day: string): Date {
  return new Date(`${day}T00:00:00`)
}

function TermBanner() {
  const { t, formatDate, siteSettings } = useI18n()
  const { start_date: start, end_date: end, is_visible, name } = siteSettings.academic_term
  if (!is_visible || name.trim() === '') {
    return null
  }
  return (
    <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 rounded-sm bg-surface-muted px-4 py-3">
      <AcademicTermBadge variant="inline" className="text-sm font-medium text-foreground" />
      {typeof start === 'string' && typeof end === 'string' && (
        <span className="text-xs tabular-nums text-text-muted">
          {t('portal.agenda.dateRange', {
            start: formatDate(localDay(start)),
            end: formatDate(localDay(end)),
          })}
        </span>
      )}
    </div>
  )
}

export function AcademicAgenda({
  props,
}: {
  readonly props: WidgetProps<'academic_agenda_term'>
}) {
  const { t } = useI18n()
  const titleId = useId()
  const hasTitle = props.title !== ''
  return (
    <section
      aria-labelledby={hasTitle ? titleId : undefined}
      aria-label={hasTitle ? undefined : t('home.agendaTitle')}
      className="space-y-5 rounded-md border border-border bg-surface p-6 shadow-card"
    >
      {hasTitle && (
        <h2
          id={titleId}
          className="flex items-center gap-2 border-b border-border pb-3 font-display text-2xl font-medium tracking-tight wrap-anywhere text-foreground"
        >
          <CalendarDays className="h-5 w-5 shrink-0 text-accent" aria-hidden="true" />
          <span>{props.title}</span>
        </h2>
      )}
      {props.show_term_banner && <TermBanner />}
      {props.show_upcoming_agenda && <AgendaList limit={props.agenda_limit} />}
    </section>
  )
}
