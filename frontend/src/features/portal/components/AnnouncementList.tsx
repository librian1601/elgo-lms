import { Pencil, Pin, Plus } from 'lucide-react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { usePortalAnnouncementsQuery } from '../hooks/usePortalQueries.ts'
import { NEW_PORTAL_ANNOUNCEMENT_ROUTE, editPortalAnnouncementRoute } from '../utils/routes.ts'

export interface AnnouncementListProps {
  readonly limit: number
  /** Off lists the titles and dates only. */
  readonly showBody?: boolean
  /** Links to the forms of the announcements. */
  readonly editable?: boolean
}

/** The newest portal announcements, pinned ones first. */
export function AnnouncementList({
  limit,
  showBody = true,
  editable = false,
}: AnnouncementListProps) {
  const { t, locale, formatDate } = useI18n()
  const returnTo = useReturnToState()
  const announcementsQuery = usePortalAnnouncementsQuery({ limit, offset: 0 })

  if (announcementsQuery.isPending) {
    return (
      <div role="status" aria-live="polite" className="divide-y divide-border">
        {Array.from({ length: 3 }, (_, idx) => (
          <div key={idx} className="space-y-2 py-4 first:pt-1 last:pb-0">
            <div className="h-3 w-28 animate-pulse rounded-sm bg-surface-muted" />
            <div className="h-5 w-3/4 animate-pulse rounded-sm bg-surface-muted" />
            <div className="h-4 w-full animate-pulse rounded-sm bg-surface-muted" />
          </div>
        ))}
        <span className="sr-only">{t('portal.announcements.loading')}</span>
      </div>
    )
  }
  if (announcementsQuery.isError) {
    return (
      <ErrorNotice
        message={toFormError(announcementsQuery.error, {}, {}, locale).message}
        onRetry={() => void announcementsQuery.refetch()}
      />
    )
  }
  const announcements = announcementsQuery.data.items
  if (announcements.length === 0) {
    return (
      <div className="space-y-3 py-6">
        <p className="text-sm font-medium text-foreground">
          {t('portal.announcements.emptyTitle')}
        </p>
        <p className="max-w-prose text-sm text-text-muted">
          {t('portal.announcements.emptyBody')}
        </p>
        {editable && (
          <div className="pt-1">
            <Link
              to={NEW_PORTAL_ANNOUNCEMENT_ROUTE}
              state={returnTo}
              className={buttonClassName('primary', 'sm')}
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('portal.admin.createAnnouncement')}</span>
            </Link>
          </div>
        )}
      </div>
    )
  }
  return (
    <ol className="divide-y divide-border">
      {announcements.map((item) => {
        const displayDate = item.published_at ?? item.created_at
        return (
          <li key={item.id} className="py-5 first:pt-1 last:pb-0">
            <article className="flex gap-4">
              <div className="pt-1.5">
                <span
                  aria-hidden="true"
                  className={
                    item.pinned
                      ? 'block h-2 w-2 rounded-full bg-accent'
                      : 'block h-2 w-2 rounded-full bg-border'
                  }
                />
              </div>
              <div className="min-w-0 flex-1 space-y-1.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
                    <time dateTime={displayDate}>{formatDate(displayDate)}</time>
                    {item.pinned && (
                      <>
                        <span className="text-border" aria-hidden="true">
                          /
                        </span>
                        <span className="inline-flex items-center gap-1 font-medium text-accent-foreground">
                          <Pin className="h-3 w-3" aria-hidden="true" />
                          <span>{t('portal.announcements.pinnedBadge')}</span>
                        </span>
                      </>
                    )}
                  </div>
                  {editable && (
                    <Link
                      to={editPortalAnnouncementRoute(item.id)}
                      state={returnTo}
                      aria-label={t('portal.announcements.editItemAria', {
                        title: item.title,
                      })}
                      className={buttonClassName('ghost', 'sm')}
                    >
                      <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                    </Link>
                  )}
                </div>
                <h3 className="text-base font-semibold leading-snug wrap-anywhere text-foreground">
                  {item.title}
                </h3>
                {showBody && (
                  <SafeContent
                    content={item.body_html}
                    format="html"
                    className="text-sm leading-relaxed text-text-muted"
                  />
                )}
              </div>
            </article>
          </li>
        )
      })}
    </ol>
  )
}
