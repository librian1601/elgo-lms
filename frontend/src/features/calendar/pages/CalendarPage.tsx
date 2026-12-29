import {
  AlertTriangle,
  ArrowUpRight,
  Calendar as CalendarIcon,
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  Download,
  List,
  RefreshCw,
  Rss,
  Trash2,
  X,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { Button, buttonClassName, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { triggerBlobDownload } from '../../courses/utils/courseTransfer.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { resolveSafeInternalLink } from '../../notifications/utils/notificationUtils.ts'
import { buildAbsoluteFeedUrl } from '../api.ts'
import {
  useCalendarEventsQuery,
  useCalendarFeedTokenQuery,
  useRevokeCalendarFeedTokenMutation,
  useRotateCalendarFeedTokenMutation,
} from '../hooks/useCalendarQueries.ts'
import { CALENDAR_SOURCE_TYPES } from '../types.ts'
import type {
  CalendarEvent,
  CalendarEventSourceType,
  CalendarFeedTokenIssued,
} from '../types.ts'
import {
  buildCalendarMonthGrid,
  filterCalendarEvents,
  groupCalendarEventsByDate,
  monthGridRange,
  toLocalDateKey,
} from '../utils/calendarUtils.ts'

const WEEKDAY_KEYS: readonly TranslationKey[] = [
  'calendar.weekdayMo',
  'calendar.weekdayTu',
  'calendar.weekdayWe',
  'calendar.weekdayTh',
  'calendar.weekdayFr',
  'calendar.weekdaySa',
  'calendar.weekdaySu',
]

const SOURCE_LABEL_KEYS: Readonly<Record<CalendarEventSourceType, TranslationKey>> = {
  assignment_due: 'calendar.source.assignment_due',
  quiz_open: 'calendar.source.quiz_open',
  quiz_close: 'calendar.source.quiz_close',
  attendance_session: 'calendar.source.attendance_session',
  portal_agenda: 'calendar.source.portal_agenda',
}

const SOURCE_TINT_CLASSES: Readonly<Record<CalendarEventSourceType, string>> = {
  assignment_due: 'bg-activity-assignment-bg text-activity-assignment-fg',
  quiz_open: 'bg-activity-quiz-bg text-activity-quiz-fg',
  quiz_close: 'bg-activity-quiz-bg text-activity-quiz-fg',
  attendance_session: 'bg-activity-resource-bg text-activity-resource-fg',
  portal_agenda: 'bg-accent-soft text-accent-foreground',
}

type ViewMode = 'month' | 'agenda'

function CalendarSubscriptionPanel() {
  const { t, locale, formatDate } = useI18n()
  const statusQuery = useCalendarFeedTokenQuery(true)
  const rotateMutation = useRotateCalendarFeedTokenMutation()
  const revokeMutation = useRevokeCalendarFeedTokenMutation()

  const [issued, setIssued] = useState<CalendarFeedTokenIssued | null>(null)
  const [copied, setCopied] = useState(false)
  const [downloading, setDownloading] = useState(false)
  const [notice, setNotice] = useState<{
    readonly tone: 'success' | 'danger'
    readonly message: string
  } | null>(null)

  const absoluteFeedUrl = issued !== null ? buildAbsoluteFeedUrl(issued.feed_url) : null

  const handleRotate = async (): Promise<void> => {
    setNotice(null)
    setCopied(false)
    try {
      const next = await rotateMutation.mutateAsync()
      setIssued(next)
      setNotice({ tone: 'success', message: t('calendar.ics.rotateSuccess') })
    } catch (error: unknown) {
      setNotice({
        tone: 'danger',
        message: toFormError(error, {}, {}, locale).message || t('calendar.ics.error'),
      })
    }
  }

  const handleRevoke = async (): Promise<void> => {
    setNotice(null)
    setCopied(false)
    try {
      await revokeMutation.mutateAsync()
      setIssued(null)
      setNotice({ tone: 'success', message: t('calendar.ics.revokeSuccess') })
    } catch (error: unknown) {
      setNotice({
        tone: 'danger',
        message: toFormError(error, {}, {}, locale).message || t('calendar.ics.error'),
      })
    }
  }

  const handleCopy = async (): Promise<void> => {
    if (absoluteFeedUrl === null || typeof navigator === 'undefined' || !navigator.clipboard) {
      return
    }
    try {
      await navigator.clipboard.writeText(absoluteFeedUrl)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2_500)
    } catch {
      setCopied(false)
    }
  }

  const handleDownloadIcs = async (): Promise<void> => {
    if (absoluteFeedUrl === null || downloading) {
      return
    }
    setDownloading(true)
    setNotice(null)
    try {
      const response = await fetch(absoluteFeedUrl, { method: 'GET' })
      if (!response.ok) {
        throw new Error(`HTTP ${response.status}`)
      }
      const blob = await response.blob()
      triggerBlobDownload(blob, 'elgo-calendar.ics')
    } catch {
      setNotice({ tone: 'danger', message: t('calendar.ics.error') })
    } finally {
      setDownloading(false)
    }
  }

  const hasToken = statusQuery.data?.has_token === true

  return (
    <section
      aria-labelledby="calendar-ics-heading"
      className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-2.5">
          <span
            aria-hidden="true"
            className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-sm bg-accent-soft text-accent-foreground"
          >
            <Rss className="h-4 w-4" />
          </span>
          <div className="space-y-0.5">
            <h2
              id="calendar-ics-heading"
              className="font-display text-base font-semibold tracking-tight text-foreground"
            >
              {t('calendar.ics.title')}
            </h2>
            <p className="text-xs text-text-muted">{t('calendar.ics.subtitle')}</p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant={hasToken ? 'secondary' : 'primary'}
            size="sm"
            loading={rotateMutation.isPending}
            onClick={() => void handleRotate()}
          >
            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{hasToken ? t('calendar.ics.rotate') : t('calendar.ics.generate')}</span>
          </Button>
          {hasToken && (
            <Button
              type="button"
              variant="ghost-danger"
              size="sm"
              loading={revokeMutation.isPending}
              onClick={() => void handleRevoke()}
            >
              <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('calendar.ics.revoke')}</span>
            </Button>
          )}
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
        <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
          <span
            aria-hidden="true"
            className={cn('h-2 w-2 rounded-full', hasToken ? 'bg-success' : 'bg-border')}
          />
          <span>{hasToken ? t('calendar.ics.activeStatus') : t('calendar.ics.inactiveStatus')}</span>
        </span>
        {hasToken && statusQuery.data?.updated_at !== undefined && (
          <span>
            ·{' '}
            {t('calendar.ics.updatedAt', {
              date: formatDate(statusQuery.data.updated_at, {
                day: 'numeric',
                month: 'short',
                year: 'numeric',
              }),
            })}
          </span>
        )}
      </div>

      {notice !== null && (
        <div
          role={notice.tone === 'danger' ? 'alert' : 'status'}
          aria-live="polite"
          className={cn(
            'rounded-sm border px-3.5 py-2.5 text-xs',
            notice.tone === 'success' && 'border-success bg-success-soft text-success-foreground',
            notice.tone === 'danger' && 'border-danger bg-danger-soft text-danger-foreground',
          )}
        >
          {notice.message}
        </div>
      )}

      {absoluteFeedUrl !== null && (
        <div className="space-y-3 rounded-sm border border-warning bg-warning-soft/50 p-3.5">
          <div className="flex items-start gap-2 text-xs text-warning-foreground">
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
            <p>{t('calendar.ics.oneTimeWarning')}</p>
          </div>
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
            <code className="min-w-0 flex-1 overflow-x-auto rounded-xs border border-border bg-surface px-2.5 py-1.5 font-mono text-xs text-foreground">
              {absoluteFeedUrl}
            </code>
            <div className="flex shrink-0 flex-wrap items-center gap-2">
              <Button type="button" variant="secondary" size="sm" onClick={() => void handleCopy()}>
                {copied ? (
                  <Check className="h-3.5 w-3.5" aria-hidden="true" />
                ) : (
                  <Copy className="h-3.5 w-3.5" aria-hidden="true" />
                )}
                <span>{copied ? t('calendar.ics.copied') : t('calendar.ics.copyUrl')}</span>
              </Button>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                loading={downloading}
                onClick={() => void handleDownloadIcs()}
              >
                <Download className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('calendar.ics.downloadIcs')}</span>
              </Button>
            </div>
          </div>
        </div>
      )}
    </section>
  )
}

export function CalendarPage() {
  const { t, locale, formatDate } = useI18n()
  const [today] = useState(() => new Date())
  const todayKey = toLocalDateKey(today)

  const [cursor, setCursor] = useState<{ readonly year: number; readonly month: number }>(() => ({
    year: today.getFullYear(),
    month: today.getMonth(),
  }))
  const [viewMode, setViewMode] = useState<ViewMode>('month')
  const [selectedCourseId, setSelectedCourseId] = useState<string>('')
  const [selectedTypes, setSelectedTypes] = useState<ReadonlySet<CalendarEventSourceType>>(
    () => new Set<CalendarEventSourceType>(),
  )
  const [selectedDateKey, setSelectedDateKey] = useState<string>(() => todayKey)
  const [selectedEvent, setSelectedEvent] = useState<CalendarEvent | null>(null)

  const range = useMemo(() => monthGridRange(cursor.year, cursor.month), [cursor.month, cursor.year])
  const cells = useMemo(
    () => buildCalendarMonthGrid(cursor.year, cursor.month),
    [cursor.month, cursor.year],
  )

  const calendarQuery = useCalendarEventsQuery(range, true)

  const filteredEvents = useMemo(
    () => filterCalendarEvents(calendarQuery.data?.items ?? [], selectedTypes, selectedCourseId),
    [calendarQuery.data?.items, selectedCourseId, selectedTypes],
  )
  const eventsByDate = useMemo(() => groupCalendarEventsByDate(filteredEvents), [filteredEvents])

  const monthLabel = useMemo(
    () =>
      formatDate(new Date(cursor.year, cursor.month, 1), {
        month: 'long',
        year: 'numeric',
      }),
    [cursor.month, cursor.year, formatDate],
  )

  const goPrevMonth = (): void => {
    setCursor((c) => (c.month === 0 ? { year: c.year - 1, month: 11 } : { year: c.year, month: c.month - 1 }))
  }
  const goNextMonth = (): void => {
    setCursor((c) => (c.month === 11 ? { year: c.year + 1, month: 0 } : { year: c.year, month: c.month + 1 }))
  }
  const jumpToday = (): void => {
    setCursor({ year: today.getFullYear(), month: today.getMonth() })
    setSelectedDateKey(todayKey)
  }

  const toggleSourceType = (sourceType: CalendarEventSourceType): void => {
    setSelectedTypes((current) => {
      const next = new Set(current)
      if (next.has(sourceType)) {
        next.delete(sourceType)
      } else {
        next.add(sourceType)
      }
      return next
    })
  }

  const courses = calendarQuery.data?.courses ?? []
  const selectedDayEvents = eventsByDate.get(selectedDateKey) ?? []

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {t('calendar.pageTitle')}
          </h1>
          <p className="text-sm text-text-muted">{t('calendar.pageSubtitle')}</p>
        </div>

        <div
          role="group"
          aria-label={t('calendar.viewSwitchAria')}
          className="inline-flex rounded-sm border border-border bg-surface p-0.5"
        >
          <button
            type="button"
            aria-pressed={viewMode === 'month'}
            onClick={() => setViewMode('month')}
            className={cn(
              'inline-flex cursor-pointer items-center gap-1.5 rounded-xs px-3 py-1.5 text-xs font-medium transition-colors',
              viewMode === 'month'
                ? 'bg-primary text-primary-foreground'
                : 'text-text-muted hover:text-foreground',
            )}
          >
            <CalendarIcon className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('calendar.viewMonth')}</span>
          </button>
          <button
            type="button"
            aria-pressed={viewMode === 'agenda'}
            onClick={() => setViewMode('agenda')}
            className={cn(
              'inline-flex cursor-pointer items-center gap-1.5 rounded-xs px-3 py-1.5 text-xs font-medium transition-colors',
              viewMode === 'agenda'
                ? 'bg-primary text-primary-foreground'
                : 'text-text-muted hover:text-foreground',
            )}
          >
            <List className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('calendar.viewAgenda')}</span>
          </button>
        </div>
      </header>

      {/* Month Controls & Filters */}
      <div className="space-y-3 rounded-md border border-border bg-surface p-4 shadow-card">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={goPrevMonth}
              aria-label={t('calendar.prevMonth')}
            >
              <ChevronLeft className="h-4 w-4" aria-hidden="true" />
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={jumpToday}>
              {t('calendar.today')}
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={goNextMonth}
              aria-label={t('calendar.nextMonth')}
            >
              <ChevronRight className="h-4 w-4" aria-hidden="true" />
            </Button>
            <h2 className="ms-2 font-display text-lg font-medium text-foreground">{monthLabel}</h2>
          </div>

          <select
            aria-label={t('calendar.courseFilterLabel')}
            value={selectedCourseId}
            onChange={(event) => setSelectedCourseId(event.target.value)}
            className="h-8 max-w-full rounded-sm border border-border bg-surface px-2.5 text-xs text-foreground focus-visible:outline-2 focus-visible:outline-primary"
          >
            <option value="">{t('calendar.allCourses')}</option>
            {courses.map((course) => (
              <option key={course.id} value={course.id}>
                {course.code} — {course.title}
              </option>
            ))}
          </select>
        </div>

        <div
          role="group"
          aria-label={t('calendar.typeFilterAria')}
          className="flex flex-wrap items-center gap-1.5 border-t border-border pt-3"
        >
          {CALENDAR_SOURCE_TYPES.map((sourceType) => {
            const active = selectedTypes.has(sourceType)
            return (
              <button
                key={sourceType}
                type="button"
                aria-pressed={active}
                onClick={() => toggleSourceType(sourceType)}
                className={cn(
                  'cursor-pointer rounded-sm border px-2.5 py-1 text-xs font-medium transition-colors',
                  'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                  active
                    ? cn('border-primary', SOURCE_TINT_CLASSES[sourceType])
                    : 'border-border bg-bg text-text-muted hover:bg-surface-muted hover:text-foreground',
                )}
              >
                {t(SOURCE_LABEL_KEYS[sourceType])}
              </button>
            )
          })}
        </div>
      </div>

      {/* Calendar Content */}
      {calendarQuery.isPending ? (
        <p aria-live="polite" className="py-8 text-center text-sm text-text-muted">
          {t('calendar.loading')}
        </p>
      ) : calendarQuery.isError ? (
        <ErrorNotice
          message={toFormError(calendarQuery.error, {}, {}, locale).message || t('calendar.loadError')}
          onRetry={() => void calendarQuery.refetch()}
        />
      ) : viewMode === 'month' ? (
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-12 lg:items-start">
          {/* Month Grid */}
          <div className="overflow-hidden rounded-md border border-border bg-surface shadow-card lg:col-span-8">
            <div className="grid grid-cols-7 border-b border-border bg-surface-muted/50 text-center">
              {WEEKDAY_KEYS.map((key) => (
                <div key={key} className="py-2 text-xs font-medium text-text-muted">
                  {t(key)}
                </div>
              ))}
            </div>

            <div className="grid grid-cols-7 divide-x divide-y divide-border" role="grid" aria-label={monthLabel}>
              {cells.map((cell) => {
                const dayEvents = eventsByDate.get(cell.dateKey) ?? []
                const isToday = cell.dateKey === todayKey
                const isSelected = cell.dateKey === selectedDateKey
                return (
                  <div
                    key={cell.dateKey}
                    role="gridcell"
                    onClick={() => setSelectedDateKey(cell.dateKey)}
                    className={cn(
                      'min-h-20 cursor-pointer p-1.5 transition-colors sm:min-h-24 sm:p-2',
                      !cell.inCurrentMonth && 'bg-bg/60 text-text-muted',
                      isSelected && 'bg-surface-muted/70',
                    )}
                  >
                    <div className="flex items-center justify-between gap-1">
                      <span
                        className={cn(
                          'inline-flex h-6 w-6 items-center justify-center rounded-sm text-xs tabular-nums',
                          isToday
                            ? 'bg-accent font-semibold text-accent-contrast'
                            : isSelected
                              ? 'border border-primary font-semibold text-foreground'
                              : cell.inCurrentMonth
                                ? 'font-medium text-foreground'
                                : 'text-text-muted',
                        )}
                      >
                        {cell.day}
                      </span>
                      {dayEvents.length > 0 && (
                        <span className="h-1.5 w-1.5 rounded-full bg-accent sm:hidden" aria-hidden="true" />
                      )}
                    </div>

                    <div className="mt-1 hidden space-y-1 sm:block">
                      {dayEvents.slice(0, 2).map((ev) => (
                        <button
                          key={ev.id}
                          type="button"
                          onClick={(event) => {
                            event.stopPropagation()
                            setSelectedDateKey(cell.dateKey)
                            setSelectedEvent(ev)
                          }}
                          className={cn(
                            'block w-full cursor-pointer truncate rounded-xs px-1.5 py-0.5 text-start text-[11px] font-medium transition-opacity hover:opacity-85',
                            SOURCE_TINT_CLASSES[ev.source_type],
                          )}
                        >
                          {ev.title}
                        </button>
                      ))}
                      {dayEvents.length > 2 && (
                        <p className="px-1 text-[11px] font-medium text-text-muted">
                          {t('calendar.moreEvents', { count: dayEvents.length - 2 })}
                        </p>
                      )}
                    </div>
                  </div>
                )
              })}
            </div>
          </div>

          {/* Selected Day Panel */}
          <aside className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card lg:col-span-4">
            <div className="border-b border-border pb-3">
              <h3 className="font-display text-base font-semibold text-foreground">
                {formatDate(`${selectedDateKey}T00:00:00`, {
                  weekday: 'long',
                  day: 'numeric',
                  month: 'long',
                  year: 'numeric',
                })}
              </h3>
              <p className="mt-0.5 text-xs text-text-muted">
                {selectedDayEvents.length === 1
                  ? t('calendar.eventCountOne', { count: 1 })
                  : t('calendar.eventCountMany', { count: selectedDayEvents.length })}
              </p>
            </div>

            {selectedDayEvents.length === 0 ? (
              <p className="py-4 text-xs text-text-muted">{t('calendar.emptyDay')}</p>
            ) : (
              <ul className="divide-y divide-border">
                {selectedDayEvents.map((ev) => (
                  <li key={ev.id} className="py-3 first:pt-0 last:pb-0">
                    <button
                      type="button"
                      onClick={() => setSelectedEvent(ev)}
                      className="block w-full cursor-pointer space-y-1 text-start hover:opacity-85 focus-visible:outline-2 focus-visible:outline-primary"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span
                          className={cn(
                            'rounded-xs px-1.5 py-0.5 text-[11px] font-medium',
                            SOURCE_TINT_CLASSES[ev.source_type],
                          )}
                        >
                          {t(SOURCE_LABEL_KEYS[ev.source_type])}
                        </span>
                        <time
                          dateTime={ev.starts_at}
                          className="font-mono text-xs text-text-muted tabular-nums"
                        >
                          {formatDate(ev.starts_at, { hour: '2-digit', minute: '2-digit' })}
                        </time>
                      </div>
                      <p className="text-sm font-medium text-foreground">{ev.title}</p>
                      {ev.course_title !== undefined && (
                        <p className="text-xs text-text-muted">{ev.course_title}</p>
                      )}
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </aside>
        </div>
      ) : (
        /* Agenda List View */
        <div className="rounded-md border border-border bg-surface shadow-card">
          {filteredEvents.length === 0 ? (
            <p className="px-6 py-10 text-center text-sm text-text-muted">
              {t('calendar.emptyMonth')}
            </p>
          ) : (
            <ul className="divide-y divide-border">
              {filteredEvents.map((ev) => {
                const safeLink = resolveSafeInternalLink(ev.link_url)
                return (
                  <li
                    key={ev.id}
                    className="flex flex-col justify-between gap-3 px-5 py-4 sm:flex-row sm:items-center"
                  >
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span
                          className={cn(
                            'rounded-xs px-2 py-0.5 text-xs font-medium',
                            SOURCE_TINT_CLASSES[ev.source_type],
                          )}
                        >
                          {t(SOURCE_LABEL_KEYS[ev.source_type])}
                        </span>
                        {ev.course_title !== undefined && (
                          <span className="text-xs text-text-muted">{ev.course_title}</span>
                        )}
                      </div>
                      <button
                        type="button"
                        onClick={() => setSelectedEvent(ev)}
                        className="cursor-pointer text-start text-sm font-semibold text-foreground hover:text-primary hover:underline"
                      >
                        {ev.title}
                      </button>
                      {ev.description !== '' && (
                        <p className="line-clamp-2 text-xs text-text-muted">{ev.description}</p>
                      )}
                    </div>

                    <div className="flex shrink-0 items-center gap-3">
                      <time
                        dateTime={ev.starts_at}
                        className="font-mono text-xs text-text-muted tabular-nums"
                      >
                        {formatDate(ev.starts_at, {
                          day: 'numeric',
                          month: 'short',
                          hour: '2-digit',
                          minute: '2-digit',
                        })}
                      </time>
                      {safeLink !== null && (
                        <Link to={safeLink} className={buttonClassName('secondary', 'sm')}>
                          <span>{t('calendar.openActivity')}</span>
                          <ArrowUpRight className="h-3.5 w-3.5" aria-hidden="true" />
                        </Link>
                      )}
                    </div>
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      )}

      {/* Event Detail Modal */}
      {selectedEvent !== null && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-overlay p-4"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) {
              setSelectedEvent(null)
            }
          }}
        >
          <div
            role="dialog"
            aria-modal="true"
            aria-labelledby="calendar-event-detail-title"
            className="w-full max-w-md space-y-4 rounded-md border border-border bg-surface p-6 shadow-popover"
          >
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0 space-y-1">
                <span
                  className={cn(
                    'inline-block rounded-xs px-2 py-0.5 text-xs font-medium',
                    SOURCE_TINT_CLASSES[selectedEvent.source_type],
                  )}
                >
                  {t(SOURCE_LABEL_KEYS[selectedEvent.source_type])}
                </span>
                <h2
                  id="calendar-event-detail-title"
                  className="font-display text-lg font-semibold text-foreground"
                >
                  {selectedEvent.title}
                </h2>
              </div>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                aria-label={t('calendar.closeDetail')}
                onClick={() => setSelectedEvent(null)}
                className="px-2"
              >
                <X className="h-4 w-4" aria-hidden="true" />
              </Button>
            </div>

            <dl className="space-y-2 border-t border-border pt-3 text-sm">
              {selectedEvent.course_title !== undefined && (
                <div className="flex justify-between gap-4">
                  <dt className="text-text-muted">{t('calendar.detailCourse')}</dt>
                  <dd className="text-end font-medium text-foreground">
                    {selectedEvent.course_title}
                  </dd>
                </div>
              )}
              <div className="flex justify-between gap-4">
                <dt className="text-text-muted">{t('calendar.detailStarts')}</dt>
                <dd className="text-end font-mono text-xs tabular-nums text-foreground">
                  {formatDate(selectedEvent.starts_at, {
                    weekday: 'short',
                    day: 'numeric',
                    month: 'short',
                    year: 'numeric',
                    hour: '2-digit',
                    minute: '2-digit',
                  })}
                </dd>
              </div>
              {selectedEvent.ends_at !== undefined && selectedEvent.ends_at !== null && (
                <div className="flex justify-between gap-4">
                  <dt className="text-text-muted">{t('calendar.detailEnds')}</dt>
                  <dd className="text-end font-mono text-xs tabular-nums text-foreground">
                    {formatDate(selectedEvent.ends_at, {
                      weekday: 'short',
                      day: 'numeric',
                      month: 'short',
                      year: 'numeric',
                      hour: '2-digit',
                      minute: '2-digit',
                    })}
                  </dd>
                </div>
              )}
            </dl>

            {selectedEvent.description !== '' && (
              <p className="border-t border-border pt-3 text-sm leading-relaxed text-text-muted">
                {selectedEvent.description}
              </p>
            )}

            <div className="flex items-center justify-end gap-2 border-t border-border pt-4">
              <Button type="button" variant="secondary" size="sm" onClick={() => setSelectedEvent(null)}>
                {t('calendar.closeDetail')}
              </Button>
              {resolveSafeInternalLink(selectedEvent.link_url) !== null && (
                <Link
                  to={resolveSafeInternalLink(selectedEvent.link_url) ?? '/calendar'}
                  onClick={() => setSelectedEvent(null)}
                  className={buttonClassName('primary', 'sm')}
                >
                  <span>{t('calendar.openActivity')}</span>
                  <ArrowUpRight className="h-3.5 w-3.5" aria-hidden="true" />
                </Link>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Personal .ics Subscription Panel */}
      <CalendarSubscriptionPanel />
    </div>
  )
}
