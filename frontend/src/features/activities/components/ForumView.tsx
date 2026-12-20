import { Lock, Megaphone, MessageSquare, MessagesSquare, Pin, Plus, Users } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { buttonClassName, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { plainTextSummary } from '../../courses/utils/courseDraft.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { CourseGroupFilter } from '../../courses/groups/components/CourseGroupFilter.tsx'
import { useCourseGroupFilter } from '../../courses/groups/hooks.ts'
import {
  FORUM_THREADS_PAGE_SIZE,
  useForumQuery,
  useForumThreadsQuery,
} from '../forum/useForumQueries.ts'
import { useForumSocket } from '../forum/useForumSocket.ts'
import { formatDateTime, forumThreadRoute, newForumThreadRoute } from '../utils/format.ts'
import { ForumAuthorAvatar, ForumLiveIndicator } from './ForumChrome.tsx'

export interface ForumViewProps {
  readonly courseId: string
  readonly activityId: string
}

/**
 * Paginated, realtime-synced forum discussion list. Loaded lazily in its own
 * chunk via ActivityRegistryView.
 */
export function ForumView({ courseId, activityId }: ForumViewProps) {
  const { t, locale, formatNumber } = useI18n()
  const returnTo = useReturnToState()
  const [page, setPage] = useState(1)

  const forumQuery = useForumQuery(activityId)
  const forum = forumQuery.data

  const socket = useForumSocket(activityId, { enabled: forum !== undefined })
  const groupFilter = useCourseGroupFilter(courseId)
  const groupNames = useMemo(
    () => new Map(groupFilter.groups.map((group) => [group.id, group.name])),
    [groupFilter.groups],
  )

  const threadsQuery = useForumThreadsQuery(
    activityId,
    {
      limit: FORUM_THREADS_PAGE_SIZE,
      offset: (page - 1) * FORUM_THREADS_PAGE_SIZE,
      ...(groupFilter.groupId !== undefined ? { groupId: groupFilter.groupId } : {}),
    },
    {
      enabled: forum !== undefined,
      fallbackPolling: socket.fallbackPolling,
    },
  )

  const slotContext = useMemo(
    () => ({
      courseId,
      forumId: activityId,
      forumType: forum?.forum_type ?? null,
    }),
    [activityId, courseId, forum?.forum_type],
  )

  if (forumQuery.isPending) {
    return (
      <p aria-live="polite" className="text-sm text-text-muted">
        {t('activity.forum.loading')}
      </p>
    )
  }

  if (forumQuery.isError || forum === undefined) {
    return (
      <ErrorNotice
        message={toFormError(forumQuery.error, {}, {}, locale).message}
        onRetry={() => void forumQuery.refetch()}
      />
    )
  }

  const threads = threadsQuery.data?.items ?? []
  const total = threadsQuery.data?.total ?? 0
  const isAnnouncements = forum.forum_type === 'announcements'
  const TypeIcon = isAnnouncements ? Megaphone : MessagesSquare
  const threadCountLabel =
    total === 1
      ? t('activity.forum.threadCountOne')
      : t('activity.forum.threadCount', { count: formatNumber(total) })

  return (
    <div className="space-y-5">
      <section className="overflow-hidden rounded-md border border-border bg-surface shadow-card">
        {/* Forum meta & action header */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-4 sm:px-6">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-text-muted">
            <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
              <TypeIcon className="h-4 w-4 text-activity-forum-fg" aria-hidden="true" />
              <span>
                {isAnnouncements
                  ? t('activity.forum.typeAnnouncements')
                  : t('activity.forum.typeGeneral')}
              </span>
            </span>
            {threadsQuery.data !== undefined && (
              <span className="font-mono tabular-nums">{threadCountLabel}</span>
            )}
            <ForumLiveIndicator
              state={socket.connectionState}
              onRefresh={socket.reconnectNow}
              refreshing={threadsQuery.isFetching}
            />
          </div>

          <div className="flex flex-wrap items-end gap-3">
            <CourseGroupFilter
              className="w-full sm:w-56"
              filter={{
                ...groupFilter,
                setGroupId: (next) => {
                  setPage(1)
                  groupFilter.setGroupId(next)
                },
              }}
            />
            {forum.can_create_thread && (
              <Link
                to={newForumThreadRoute(courseId, activityId)}
                state={returnTo}
                className={buttonClassName('primary', 'sm')}
              >
                <Plus className="h-4 w-4" aria-hidden="true" />
                <span>{t('activity.forum.newThread')}</span>
              </Link>
            )}
          </div>
        </div>

        {/* Thread list states */}
        {threadsQuery.isPending ? (
          <div role="status" aria-live="polite" className="divide-y divide-border px-5 sm:px-6">
            {Array.from({ length: 3 }, (_, idx) => (
              <div key={idx} className="space-y-2 py-5">
                <div className="h-5 w-2/3 animate-pulse rounded-sm bg-surface-muted" />
                <div className="h-3.5 w-full max-w-lg animate-pulse rounded-sm bg-surface-muted" />
              </div>
            ))}
            <span className="sr-only">{t('activity.forum.loadingThreads')}</span>
          </div>
        ) : threadsQuery.isError ? (
          <div className="p-5 sm:p-6">
            <ErrorNotice
              message={toFormError(threadsQuery.error, {}, {}, locale).message}
              onRetry={() => void threadsQuery.refetch()}
            />
          </div>
        ) : threads.length === 0 ? (
          <div className="space-y-4 px-5 py-10 text-center sm:px-6">
            <p className="mx-auto max-w-md text-sm text-text-muted">
              {forum.can_create_thread
                ? t('activity.forum.emptyCanCreate')
                : isAnnouncements
                  ? t('activity.forum.emptyAnnouncements')
                  : t('activity.forum.emptyReadOnly')}
            </p>
            {forum.can_create_thread && (
              <div>
                <Link
                  to={newForumThreadRoute(courseId, activityId)}
                  state={returnTo}
                  className={buttonClassName('primary', 'sm')}
                >
                  <Plus className="h-4 w-4" aria-hidden="true" />
                  <span>{t('activity.forum.newThread')}</span>
                </Link>
              </div>
            )}
          </div>
        ) : (
          <ol className="divide-y divide-border">
            {threads.map((thread) => {
              const excerpt = plainTextSummary(thread.body_html)
              const authorName = thread.author?.full_name ?? t('activity.forum.unknownAuthor')
              const replyLabel =
                thread.reply_count === 0
                  ? t('activity.forum.noRepliesYet')
                  : thread.reply_count === 1
                    ? t('activity.forum.replyCountOne')
                    : t('activity.forum.replyCount', {
                        count: formatNumber(thread.reply_count),
                      })

              return (
                <li
                  key={thread.id}
                  className={cn(
                    'px-5 py-4 transition-colors hover:bg-surface-muted/45 sm:px-6',
                    thread.pinned && 'bg-accent-soft/25',
                  )}
                >
                  <article className="flex items-start gap-3.5">
                    <ForumAuthorAvatar author={thread.author} />
                    <div className="min-w-0 flex-1 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                        <Link
                          to={forumThreadRoute(courseId, activityId, thread.id)}
                          className="rounded-sm text-base font-semibold leading-snug wrap-anywhere text-foreground underline-offset-4 hover:text-primary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                        >
                          {thread.title}
                        </Link>
                        {thread.pinned && (
                          <span className="inline-flex items-center gap-1 text-xs font-medium text-accent-foreground">
                            <Pin className="h-3.5 w-3.5" aria-hidden="true" />
                            <span>{t('activity.forum.pinnedLabel')}</span>
                          </span>
                        )}
                        {thread.locked && (
                          <span className="inline-flex items-center gap-1 text-xs text-text-muted">
                            <Lock className="h-3.5 w-3.5" aria-hidden="true" />
                            <span>{t('activity.forum.lockedLabel')}</span>
                          </span>
                        )}
                        {thread.group_id !== undefined && (
                          <span className="inline-flex items-center gap-1 text-xs text-text-muted">
                            <Users className="h-3.5 w-3.5" aria-hidden="true" />
                            <span>{groupNames.get(thread.group_id) ?? t('groups.threadGroupUnknown')}</span>
                          </span>
                        )}
                      </div>

                      {excerpt !== '' && (
                        <p className="line-clamp-2 max-w-2xl text-sm leading-relaxed text-text-muted">
                          {excerpt}
                        </p>
                      )}

                      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 pt-0.5 text-xs text-text-muted">
                        <span>{t('activity.forum.startedBy', { author: authorName })}</span>
                        <span className="inline-flex items-center gap-1 font-mono tabular-nums">
                          <MessageSquare className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{replyLabel}</span>
                        </span>
                        <time dateTime={thread.last_activity_at}>
                          {t('activity.forum.lastActivity', {
                            time: formatDateTime(thread.last_activity_at, locale),
                          })}
                        </time>
                      </div>
                    </div>
                  </article>
                </li>
              )
            })}
          </ol>
        )}
      </section>

      <Pagination
        page={page}
        pageSize={FORUM_THREADS_PAGE_SIZE}
        total={total}
        busy={threadsQuery.isFetching}
        onPageChange={setPage}
      />

      <ExtensionSlot name="forum.list.after" context={slotContext} />
    </div>
  )
}
