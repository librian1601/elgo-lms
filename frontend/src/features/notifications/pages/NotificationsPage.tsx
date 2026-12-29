import { Bell, Check, CheckCheck, Info, Save, SlidersHorizontal } from 'lucide-react'
import { useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router'
import { Button, StatusIndicator, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { listNotificationsApi } from '../api.ts'
import {
  useMarkAllNotificationsReadMutation,
  useMarkNotificationReadMutation,
  useNotificationListQuery,
  useNotificationPreferencesQuery,
  useUpdateNotificationPreferencesMutation,
} from '../hooks/useNotificationQueries.ts'
import { NOTIFICATION_CATEGORIES } from '../types.ts'
import type { NotificationCategory, NotificationItem, NotificationPreference } from '../types.ts'
import { resolveSafeInternalLink } from '../utils/notificationUtils.ts'

const CATEGORY_LABEL_KEYS: Readonly<Record<NotificationCategory, TranslationKey>> = {
  assignment: 'notifications.category.assignment',
  quiz: 'notifications.category.quiz',
  grade: 'notifications.category.grade',
  announcement: 'notifications.category.announcement',
  enrollment: 'notifications.category.enrollment',
  system: 'notifications.category.system',
}

type ActiveTab = 'inbox' | 'preferences'
type FilterMode = 'all' | 'unread'

function PreferencesPanel() {
  const { t, locale } = useI18n()
  const prefsQuery = useNotificationPreferencesQuery(true)
  const saveMutation = useUpdateNotificationPreferencesMutation()
  const [draft, setDraft] = useState<readonly NotificationPreference[] | null>(null)
  const [savedNotice, setSavedNotice] = useState(false)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const serverItems = prefsQuery.data?.items ?? []
  const items = draft ?? serverItems
  const isDirty = draft !== null

  const toggle = (
    category: NotificationCategory,
    channel: 'in_app_enabled' | 'email_enabled',
    checked: boolean,
  ): void => {
    setSavedNotice(false)
    setErrorMessage(null)
    setDraft((current) => {
      const base = current ?? serverItems
      return base.map((entry) =>
        entry.category === category ? { ...entry, [channel]: checked } : entry,
      )
    })
  }

  const handleSave = async (): Promise<void> => {
    if (draft === null) {
      return
    }
    setSavedNotice(false)
    setErrorMessage(null)
    try {
      await saveMutation.mutateAsync({
        items: draft.map((entry) => ({
          category: entry.category,
          in_app_enabled: entry.in_app_enabled,
          email_enabled: entry.email_enabled,
        })),
      })
      setDraft(null)
      setSavedNotice(true)
    } catch (error: unknown) {
      setErrorMessage(toFormError(error, {}, {}, locale).message || t('notifications.preferencesError'))
    }
  }

  if (prefsQuery.isPending) {
    return (
      <p aria-live="polite" className="py-6 text-sm text-text-muted">
        {t('notifications.loading')}
      </p>
    )
  }

  if (prefsQuery.isError) {
    return (
      <ErrorNotice
        message={toFormError(prefsQuery.error, {}, {}, locale).message}
        onRetry={() => void prefsQuery.refetch()}
      />
    )
  }

  return (
    <div className="space-y-5 rounded-md border border-border bg-surface p-6 shadow-card">
      <div className="space-y-1">
        <h2 className="font-display text-lg font-medium tracking-tight text-foreground">
          {t('notifications.preferencesTitle')}
        </h2>
        <p className="text-sm text-text-muted">{t('notifications.preferencesSubtitle')}</p>
      </div>

      {!prefsQuery.data.smtp_enabled && (
        <div
          role="note"
          className="flex items-start gap-2.5 rounded-sm border border-border bg-surface-muted/60 px-4 py-3 text-xs text-text-muted"
        >
          <Info className="mt-0.5 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
          <span>{t('notifications.smtpDisabledNote')}</span>
        </div>
      )}

      {savedNotice && (
        <div
          role="status"
          aria-live="polite"
          className="rounded-sm border border-success bg-success-soft px-4 py-2.5 text-sm text-success-foreground"
        >
          {t('notifications.preferencesSaved')}
        </div>
      )}

      {errorMessage !== null && (
        <div
          role="alert"
          className="rounded-sm border border-danger bg-danger-soft px-4 py-2.5 text-sm text-danger-foreground"
        >
          {errorMessage}
        </div>
      )}

      <div className="overflow-x-auto">
        <table className="w-full border-collapse text-start text-sm">
          <thead>
            <tr className="border-b border-border text-xs font-medium text-text-muted">
              <th scope="col" className="py-2.5 pe-4 text-start">
                {t('notifications.colCategory')}
              </th>
              <th scope="col" className="px-4 py-2.5 text-center">
                {t('notifications.colInApp')}
              </th>
              <th scope="col" className="ps-4 py-2.5 text-center">
                {t('notifications.colEmail')}
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {items.map((pref) => {
              const label = t(CATEGORY_LABEL_KEYS[pref.category])
              return (
                <tr key={pref.category}>
                  <td className="py-3.5 pe-4 font-medium text-foreground">{label}</td>
                  <td className="px-4 py-3.5 text-center">
                    <input
                      type="checkbox"
                      aria-label={`${label} — ${t('notifications.colInApp')}`}
                      checked={pref.in_app_enabled}
                      onChange={(event) =>
                        toggle(pref.category, 'in_app_enabled', event.target.checked)
                      }
                      className="h-4 w-4 cursor-pointer rounded-xs border-border accent-primary"
                    />
                  </td>
                  <td className="ps-4 py-3.5 text-center">
                    <input
                      type="checkbox"
                      aria-label={`${label} — ${t('notifications.colEmail')}`}
                      checked={pref.email_enabled}
                      onChange={(event) =>
                        toggle(pref.category, 'email_enabled', event.target.checked)
                      }
                      className="h-4 w-4 cursor-pointer rounded-xs border-border accent-primary"
                    />
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>

      <div className="flex flex-wrap items-center justify-end gap-2 border-t border-border pt-4">
        <Button
          type="button"
          variant="secondary"
          disabled={!isDirty || saveMutation.isPending}
          onClick={() => {
            setDraft(null)
            setErrorMessage(null)
          }}
        >
          {t('common.cancel')}
        </Button>
        <Button
          type="button"
          variant="primary"
          loading={saveMutation.isPending}
          disabled={!isDirty || saveMutation.isPending}
          onClick={() => void handleSave()}
        >
          <Save className="h-4 w-4" aria-hidden="true" />
          <span>{saveMutation.isPending ? t('common.saving') : t('common.saveChanges')}</span>
        </Button>
      </div>
    </div>
  )
}

export function NotificationsPage() {
  const { t, locale, formatDate } = useI18n()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()

  const activeTab: ActiveTab =
    searchParams.get('tab') === 'preferences' ? 'preferences' : 'inbox'

  const [filterMode, setFilterMode] = useState<FilterMode>('all')
  const [category, setCategory] = useState<string>('')
  const [extraPages, setExtraPages] = useState<readonly NotificationItem[]>([])
  const [nextCursorOverride, setNextCursorOverride] = useState<string | undefined | null>(null)
  const [isLoadingMore, setIsLoadingMore] = useState(false)

  const queryParams = {
    unread_only: filterMode === 'unread',
    ...(category !== '' ? { category } : {}),
    limit: 20,
  }

  const listQuery = useNotificationListQuery(queryParams, activeTab === 'inbox')
  const markReadMutation = useMarkNotificationReadMutation()
  const markAllMutation = useMarkAllNotificationsReadMutation()

  const handleFilterChange = (nextMode: FilterMode): void => {
    setFilterMode(nextMode)
    setExtraPages([])
    setNextCursorOverride(null)
  }

  const handleCategoryChange = (nextCategory: string): void => {
    setCategory(nextCategory)
    setExtraPages([])
    setNextCursorOverride(null)
  }

  const firstPageItems = listQuery.data?.items ?? []
  const seenIds = new Set(firstPageItems.map((item) => item.id))
  const combinedItems = [
    ...firstPageItems,
    ...extraPages.filter((item) => !seenIds.has(item.id)),
  ]
  const nextCursor =
    nextCursorOverride === null ? listQuery.data?.next_cursor : nextCursorOverride
  const unreadCount = listQuery.data?.unread_count ?? 0

  const handleLoadMore = async (): Promise<void> => {
    if (nextCursor === undefined || isLoadingMore) {
      return
    }
    setIsLoadingMore(true)
    try {
      const page = await listNotificationsApi({
        ...queryParams,
        cursor: nextCursor,
      })
      setExtraPages((prev) => [...prev, ...page.items])
      setNextCursorOverride(page.next_cursor)
    } finally {
      setIsLoadingMore(false)
    }
  }

  const handleOpenItem = (item: NotificationItem): void => {
    if (item.read_at === null || item.read_at === undefined) {
      markReadMutation.mutate(item.id)
    }
    const safeTarget = resolveSafeInternalLink(item.link_url)
    if (safeTarget !== null) {
      void navigate(safeTarget)
    }
  }

  const setTab = (tab: ActiveTab): void => {
    const next = new URLSearchParams(searchParams)
    if (tab === 'preferences') {
      next.set('tab', 'preferences')
    } else {
      next.delete('tab')
    }
    setSearchParams(next, { replace: true })
  }

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {t('notifications.title')}
          </h1>
          <p className="text-sm text-text-muted">{t('notifications.subtitle')}</p>
        </div>

        <div className="flex items-center gap-2">
          <div
            role="tablist"
            aria-label={t('notifications.title')}
            className="inline-flex rounded-sm border border-border bg-surface p-0.5"
          >
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === 'inbox'}
              onClick={() => setTab('inbox')}
              className={cn(
                'inline-flex cursor-pointer items-center gap-1.5 rounded-xs px-3 py-1.5 text-xs font-medium transition-colors',
                activeTab === 'inbox'
                  ? 'bg-primary text-primary-foreground'
                  : 'text-text-muted hover:text-foreground',
              )}
            >
              <Bell className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('notifications.tabInbox')}</span>
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === 'preferences'}
              onClick={() => setTab('preferences')}
              className={cn(
                'inline-flex cursor-pointer items-center gap-1.5 rounded-xs px-3 py-1.5 text-xs font-medium transition-colors',
                activeTab === 'preferences'
                  ? 'bg-primary text-primary-foreground'
                  : 'text-text-muted hover:text-foreground',
              )}
            >
              <SlidersHorizontal className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('notifications.tabPreferences')}</span>
            </button>
          </div>
        </div>
      </header>

      {activeTab === 'preferences' ? (
        <PreferencesPanel />
      ) : (
        <div className="space-y-4">
          {/* Filters & Mark All Read bar */}
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-border bg-surface px-4 py-3 shadow-card">
            <div className="flex flex-wrap items-center gap-2">
              <div className="inline-flex rounded-sm border border-border bg-bg p-0.5">
                <button
                  type="button"
                  onClick={() => handleFilterChange('all')}
                  className={cn(
                    'cursor-pointer rounded-xs px-3 py-1 text-xs font-medium transition-colors',
                    filterMode === 'all'
                      ? 'bg-surface text-foreground shadow-sm'
                      : 'text-text-muted hover:text-foreground',
                  )}
                >
                  {t('notifications.filterAll')}
                </button>
                <button
                  type="button"
                  onClick={() => handleFilterChange('unread')}
                  className={cn(
                    'cursor-pointer rounded-xs px-3 py-1 text-xs font-medium transition-colors',
                    filterMode === 'unread'
                      ? 'bg-surface text-foreground shadow-sm'
                      : 'text-text-muted hover:text-foreground',
                  )}
                >
                  {t('notifications.filterUnread')}
                </button>
              </div>

              <select
                aria-label={t('notifications.categoryFilterLabel')}
                value={category}
                onChange={(event) => handleCategoryChange(event.target.value)}
                className="h-8 rounded-sm border border-border bg-surface px-2.5 text-xs text-foreground focus-visible:outline-2 focus-visible:outline-primary"
              >
                <option value="">{t('notifications.categoryAll')}</option>
                {NOTIFICATION_CATEGORIES.map((cat) => (
                  <option key={cat} value={cat}>
                    {t(CATEGORY_LABEL_KEYS[cat])}
                  </option>
                ))}
              </select>
            </div>

            {unreadCount > 0 && (
              <Button
                type="button"
                variant="secondary"
                size="sm"
                loading={markAllMutation.isPending}
                onClick={() => markAllMutation.mutate()}
              >
                <CheckCheck className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('notifications.markAllRead')}</span>
              </Button>
            )}
          </div>

          {/* Notification feed */}
          <div className="rounded-md border border-border bg-surface shadow-card">
            {listQuery.isPending ? (
              <p aria-live="polite" className="px-6 py-10 text-center text-sm text-text-muted">
                {t('notifications.loading')}
              </p>
            ) : listQuery.isError ? (
              <div className="p-6">
                <ErrorNotice
                  message={toFormError(listQuery.error, {}, {}, locale).message}
                  onRetry={() => void listQuery.refetch()}
                />
              </div>
            ) : combinedItems.length === 0 ? (
              <div className="space-y-1.5 px-6 py-12 text-center">
                <p className="text-sm font-medium text-foreground">
                  {filterMode === 'unread'
                    ? t('notifications.emptyUnread')
                    : t('notifications.emptyTitle')}
                </p>
                {filterMode === 'all' && (
                  <p className="mx-auto max-w-md text-xs text-text-muted">
                    {t('notifications.emptyBody')}
                  </p>
                )}
              </div>
            ) : (
              <>
                <ul className="divide-y divide-border">
                  {combinedItems.map((item) => {
                    const isUnread = item.read_at === null || item.read_at === undefined
                    const safeLink = resolveSafeInternalLink(item.link_url)
                    return (
                      <li
                        key={item.id}
                        className={cn(
                          'flex flex-col justify-between gap-3 px-5 py-4 sm:flex-row sm:items-start',
                          isUnread && 'bg-accent-soft/30',
                        )}
                      >
                        <div className="flex min-w-0 flex-1 items-start gap-3">
                          <span
                            aria-hidden="true"
                            className={cn(
                              'mt-1.5 h-2 w-2 shrink-0 rounded-full',
                              isUnread ? 'bg-accent' : 'bg-border',
                            )}
                          />
                          <div className="min-w-0 flex-1 space-y-1">
                            <div className="flex flex-wrap items-center gap-2 text-xs text-text-muted">
                              <StatusIndicator
                                label={t(CATEGORY_LABEL_KEYS[item.category])}
                                tone={isUnread ? 'warning' : 'neutral'}
                                variant="quiet"
                              />
                              <span aria-hidden="true" className="text-border">
                                ·
                              </span>
                              <time dateTime={item.created_at}>
                                {formatDate(item.created_at, {
                                  day: 'numeric',
                                  month: 'short',
                                  year: 'numeric',
                                  hour: '2-digit',
                                  minute: '2-digit',
                                })}
                              </time>
                            </div>

                            {safeLink !== null ? (
                              <button
                                type="button"
                                onClick={() => handleOpenItem(item)}
                                className="cursor-pointer text-start text-sm font-semibold text-foreground underline-offset-4 hover:text-primary hover:underline focus-visible:outline-2 focus-visible:outline-primary"
                              >
                                {item.title}
                              </button>
                            ) : (
                              <p className="text-sm font-semibold text-foreground">{item.title}</p>
                            )}

                            {item.body !== '' && (
                              <p className="text-sm text-text-muted">{item.body}</p>
                            )}
                          </div>
                        </div>

                        {isUnread && (
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => markReadMutation.mutate(item.id)}
                            className="shrink-0 self-start"
                          >
                            <Check className="h-3.5 w-3.5" aria-hidden="true" />
                            <span>{t('notifications.markRead')}</span>
                          </Button>
                        )}
                      </li>
                    )
                  })}
                </ul>

                {nextCursor !== undefined && (
                  <div className="border-t border-border px-5 py-3.5 text-center">
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      loading={isLoadingMore}
                      onClick={() => void handleLoadMore()}
                    >
                      {isLoadingMore ? t('notifications.loadingMore') : t('notifications.loadMore')}
                    </Button>
                  </div>
                )}
              </>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
