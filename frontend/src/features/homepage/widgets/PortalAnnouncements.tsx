import { useId } from 'react'
import { useI18n } from '../../../core/i18n/index.ts'
import { AnnouncementList } from '../../portal/components/AnnouncementList.tsx'
import type { WidgetProps } from '../types.ts'

export function PortalAnnouncements({
  props,
}: {
  readonly props: WidgetProps<'portal_announcements'>
}) {
  const { t } = useI18n()
  const titleId = useId()
  const hasTitle = props.title !== ''
  return (
    <section
      aria-labelledby={hasTitle ? titleId : undefined}
      aria-label={hasTitle ? undefined : t('home.announcementsTitle')}
      className="space-y-5 rounded-md border border-border bg-surface p-6 shadow-card"
    >
      {hasTitle && (
        <h2
          id={titleId}
          className="border-b border-border pb-3 font-display text-2xl font-medium tracking-tight wrap-anywhere text-foreground"
        >
          {props.title}
        </h2>
      )}
      <AnnouncementList limit={props.limit} showBody={props.show_excerpt} />
    </section>
  )
}
