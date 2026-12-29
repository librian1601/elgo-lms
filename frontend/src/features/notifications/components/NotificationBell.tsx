import { Bell, CheckCheck } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import {
  useMarkAllNotificationsReadMutation,
  useMarkNotificationReadMutation,
  useNotificationPopoverQuery,
  useUnreadNotificationCountQuery,
} from '../hooks/useNotificationQueries.ts'
import { useNotificationRealtime } from '../hooks/useNotificationRealtime.ts'
import type { NotificationItem } from '../types.ts'
import { formatUnreadBadge, resolveSafeInternalLink } from '../utils/notificationUtils.ts'

export interface NotificationBellProps {
  readonly enabled: boolean
}

export function NotificationBell({ enabled }: NotificationBellProps) {
  const { t, formatDate } = useI18n()
  const location = useLocation()
  const navigate = useNavigate()
  const containerRef = useRef<HTMLDivElement>(null)
  const [openPath, setOpenPath] = useState<string | null>(null)
  const isOpen = enabled && openPath === location.pathname

  useNotificationRealtime(enabled)
  const unreadQuery = useUnreadNotificationCountQuery(enabled)
  const popoverQuery = useNotificationPopoverQuery(isOpen)
  const markReadMutation = useMarkNotificationReadMutation()
  const markAllMutation = useMarkAllNotificationsReadMutation()

  useEffect(() => {
    if (!isOpen) {
      return
    }
    const handlePointerDown = (event: MouseEvent): void => {
      if (
        containerRef.current !== null &&
        event.target instanceof Node &&
        !containerRef.current.contains(event.target)
      ) {
        setOpenPath(null)
      }
    }
    const handleKeyDown = (event: KeyboardEvent): void => {
      if (event.key === 'Escape') {
        event.preventDefault()
        setOpenPath(null)
      }
    }
    window.addEventListener('mousedown', handlePointerDown)
    window.addEventListener('keydown', handleKeyDown)
    return () => {
      window.removeEventListener('mousedown', handlePointerDown)
      window.removeEventListener('keydown', handleKeyDown)
    }
  }, [isOpen])

  if (!enabled) {
    return null
  }

  const unreadCount = popoverQuery.data?.unread_count ?? unreadQuery.data?.unread_count ?? 0
  const badge = formatUnreadBadge(unreadCount)
  const items = popoverQuery.data?.items ?? []

  const handleOpenItem = (item: NotificationItem): void => {
    setOpenPath(null)
    if (item.read_at === null || item.read_at === undefined) {
      markReadMutation.mutate(item.id)
    }
    const safeTarget = resolveSafeInternalLink(item.link_url)
    if (safeTarget !== null) {
      void navigate(safeTarget)
    }
  }

  return (
    <div ref={containerRef} className="relative">
      <button
        type="button"
        aria-expanded={isOpen}
        aria-haspopup="dialog"
        aria-label={
          badge !== null
            ? t('notifications.bellUnreadAria', { count: badge })
            : t('notifications.bellAria')
        }
        onClick={() =>
          setOpenPath((current) => (current === location.pathname ? null : location.pathname))
        }
        className={cn(
          'relative inline-flex h-9 w-9 cursor-pointer items-center justify-center rounded-sm border border-border bg-surface text-foreground transition-colors hover:bg-surface-muted',
          'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
        )}
      >
        <Bell className="h-4 w-4 text-text-muted" aria-hidden="true" />
        {badge !== null && (
          <span
            aria-hidden="true"
            className="absolute -end-1.5 -top-1.5 inline-flex min-w-5 items-center justify-center rounded-full bg-danger px-1 py-0.5 font-mono text-[10px] font-semibold leading-none text-danger-foreground tabular-nums"
          >
            {badge}
          </span>
        )}
      </button>

      {isOpen && (
        <div
          role="dialog"
          aria-label={t('notifications.title')}
          className="absolute end-0 top-full z-40 mt-2 w-80 max-w-[92vw] rounded-md border border-border bg-surface text-start shadow-popover sm:w-96"
        >
          <div className="flex items-center justify-between gap-2 border-b border-border px-4 py-3">
            <h2 className="font-display text-sm font-semibold text-foreground">
              {t('notifications.title')}
            </h2>
            {unreadCount > 0 && (
              <button
                type="button"
                disabled={markAllMutation.isPending}
                onClick={() => markAllMutation.mutate()}
                className="inline-flex cursor-pointer items-center gap-1 rounded-sm px-2 py-1 text-xs font-medium text-primary transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-primary disabled:opacity-50"
              >
                <CheckCheck className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('notifications.markAllRead')}</span>
              </button>
            )}
          </div>

          <div className="max-h-96 overflow-y-auto overscroll-contain">
            {popoverQuery.isPending ? (
              <p aria-live="polite" className="px-4 py-6 text-center text-xs text-text-muted">
                {t('notifications.loading')}
              </p>
            ) : popoverQuery.isError ? (
              <div className="space-y-2 px-4 py-6 text-center text-xs text-text-muted">
                <p>{t('notifications.loadError')}</p>
                <button
                  type="button"
                  onClick={() => void popoverQuery.refetch()}
                  className="cursor-pointer font-medium text-primary underline-offset-4 hover:underline"
                >
                  {t('common.retry')}
                </button>
              </div>
            ) : items.length === 0 ? (
              <p className="px-4 py-7 text-center text-xs text-text-muted">
                {t('notifications.emptyTitle')}
              </p>
            ) : (
              <ul className="divide-y divide-border">
                {items.map((item) => {
                  const isUnread = item.read_at === null || item.read_at === undefined
                  return (
                    <li key={item.id}>
                      <button
                        type="button"
                        onClick={() => handleOpenItem(item)}
                        className={cn(
                          'flex w-full cursor-pointer items-start gap-2.5 px-4 py-3 text-start transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-primary',
                          isUnread && 'bg-accent-soft/35',
                        )}
                      >
                        <span
                          aria-hidden="true"
                          className={cn(
                            'mt-1.5 h-2 w-2 shrink-0 rounded-full',
                            isUnread ? 'bg-accent' : 'bg-border',
                          )}
                        />
                        <div className="min-w-0 flex-1 space-y-0.5">
                          <p
                            className={cn(
                              'line-clamp-2 text-xs leading-snug wrap-anywhere',
                              isUnread ? 'font-semibold text-foreground' : 'font-medium text-foreground',
                            )}
                          >
                            {item.title}
                          </p>
                          {item.body !== '' && (
                            <p className="line-clamp-2 text-xs text-text-muted">{item.body}</p>
                          )}
                          <time
                            dateTime={item.created_at}
                            className="block text-[11px] text-text-muted"
                          >
                            {formatDate(item.created_at, {
                              day: 'numeric',
                              month: 'short',
                              hour: '2-digit',
                              minute: '2-digit',
                            })}
                          </time>
                        </div>
                      </button>
                    </li>
                  )
                })}
              </ul>
            )}
          </div>

          <div className="border-t border-border px-4 py-2.5 text-center">
            <Link
              to="/notifications"
              onClick={() => setOpenPath(null)}
              className="text-xs font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-primary"
            >
              {t('notifications.viewAll')}
            </Link>
          </div>
        </div>
      )}
    </div>
  )
}
