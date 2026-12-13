import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import type { WidgetComponentProps } from '../../../core/widgets/widgetRegistry.ts'
import { usePortalAgendaQuery } from '../../../features/portal/hooks/usePortalQueries.ts'
import { groupAgendaByLocalDate } from '../../../features/portal/utils/portalDraft.ts'
import { cn } from '../../ui/cn.ts'

const WEEKDAY_KEYS: readonly TranslationKey[] = [
  'calendar.weekdayMo',
  'calendar.weekdayTu',
  'calendar.weekdayWe',
  'calendar.weekdayTh',
  'calendar.weekdayFr',
  'calendar.weekdaySa',
  'calendar.weekdaySu',
]

const CALENDAR_AGENDA_PARAMS = { limit: 100, offset: 0 } as const

interface MonthCursor {
  readonly year: number
  readonly month: number
}

function toDateKey(year: number, monthIndex: number, day: number): string {
  const mm = String(monthIndex + 1).padStart(2, '0')
  const dd = String(day).padStart(2, '0')
  return `${year}-${mm}-${dd}`
}

function getTodayParts(): {
  readonly year: number
  readonly month: number
  readonly day: number
  readonly key: string
} {
  const now = new Date()
  const year = now.getFullYear()
  const month = now.getMonth()
  const day = now.getDate()
  return {
    year,
    month,
    day,
    key: toDateKey(year, month, day),
  }
}

function buildMonthGrid(year: number, month: number): readonly (number | null)[] {
  const firstDayOfWeek = new Date(year, month, 1).getDay()
  // Shift Sunday (0) to index 6 for Monday-first academic calendar grid.
  const leadingEmptyCount = (firstDayOfWeek + 6) % 7
  const daysInMonth = new Date(year, month + 1, 0).getDate()

  const cells: (number | null)[] = []
  for (let i = 0; i < leadingEmptyCount; i += 1) {
    cells.push(null)
  }
  for (let day = 1; day <= daysInMonth; day += 1) {
    cells.push(day)
  }
  return cells
}

export function MiniAcademicCalendar() {
  const { t, formatDate } = useI18n()
  const today = useMemo(() => getTodayParts(), [])
  const agendaQuery = usePortalAgendaQuery(CALENDAR_AGENDA_PARAMS)

  const agendaByDate = useMemo(
    () => groupAgendaByLocalDate(agendaQuery.data?.items ?? []),
    [agendaQuery.data?.items],
  )

  const [cursor, setCursor] = useState<MonthCursor>(() => ({
    year: today.year,
    month: today.month,
  }))
  const [selectedKey, setSelectedKey] = useState<string>(() => today.key)

  const monthLabel = useMemo(
    () =>
      formatDate(new Date(cursor.year, cursor.month, 1), {
        month: 'long',
        year: 'numeric',
      }),
    [cursor.month, cursor.year, formatDate],
  )

  const cells = useMemo(() => buildMonthGrid(cursor.year, cursor.month), [cursor.month, cursor.year])

  const isViewingCurrentMonth = cursor.year === today.year && cursor.month === today.month

  const goToPreviousMonth = (): void => {
    setCursor((current) =>
      current.month === 0
        ? { year: current.year - 1, month: 11 }
        : { year: current.year, month: current.month - 1 },
    )
  }

  const goToNextMonth = (): void => {
    setCursor((current) =>
      current.month === 11
        ? { year: current.year + 1, month: 0 }
        : { year: current.year, month: current.month + 1 },
    )
  }

  const jumpToToday = (): void => {
    setCursor({ year: today.year, month: today.month })
    setSelectedKey(today.key)
  }

  const selectedDateLabel = useMemo(
    () =>
      formatDate(`${selectedKey}T00:00:00`, {
        weekday: 'short',
        day: 'numeric',
        month: 'short',
        year: 'numeric',
      }),
    [formatDate, selectedKey],
  )

  const selectedItems = agendaByDate.get(selectedKey) ?? []

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <p className="text-sm font-medium text-foreground">{monthLabel}</p>

        <div className="flex items-center gap-1">
          {!isViewingCurrentMonth && (
            <button
              type="button"
              onClick={jumpToToday}
              className="me-1 cursor-pointer rounded-sm px-2 py-1 text-xs font-medium text-accent-foreground transition-colors hover:bg-accent-soft focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
            >
              {t('calendar.today')}
            </button>
          )}
          <button
            type="button"
            onClick={goToPreviousMonth}
            aria-label={t('calendar.prevMonth')}
            className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <ChevronLeft className="h-4 w-4" aria-hidden="true" />
          </button>
          <button
            type="button"
            onClick={goToNextMonth}
            aria-label={t('calendar.nextMonth')}
            className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <ChevronRight className="h-4 w-4" aria-hidden="true" />
          </button>
        </div>
      </div>

      <div className="grid grid-cols-7 gap-y-1 text-center" role="grid" aria-label={monthLabel}>
        {WEEKDAY_KEYS.map((weekdayKey) => (
          <div
            key={weekdayKey}
            role="columnheader"
            className="py-1 text-xs font-medium text-text-muted"
          >
            {t(weekdayKey)}
          </div>
        ))}

        {cells.map((day, index) => {
          if (day === null) {
            return <div key={`empty-${cursor.year}-${cursor.month}-${index}`} aria-hidden="true" />
          }

          const dateKey = toDateKey(cursor.year, cursor.month, day)
          const isToday = dateKey === today.key
          const isSelected = dateKey === selectedKey
          const dayItems = agendaByDate.get(dateKey)
          const hasEvents = dayItems !== undefined && dayItems.length > 0

          return (
            <div key={dateKey} role="gridcell" className="flex items-center justify-center">
              <button
                type="button"
                onClick={() => setSelectedKey(dateKey)}
                aria-current={isToday ? 'date' : undefined}
                aria-pressed={isSelected}
                aria-label={`${day} ${monthLabel}${hasEvents ? `, ${dayItems.map((entry) => entry.title).join(', ')}` : ''}`}
                className={cn(
                  'relative flex h-8 w-8 cursor-pointer flex-col items-center justify-center rounded-sm text-xs tabular-nums transition-colors',
                  'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                  isToday
                    ? 'bg-accent font-semibold text-accent-contrast'
                    : isSelected
                      ? 'border border-primary bg-surface-muted font-medium text-foreground'
                      : 'text-foreground hover:bg-surface-muted',
                )}
              >
                <span>{day}</span>
                {hasEvents && (
                  <span
                    aria-hidden="true"
                    className={cn(
                      'absolute bottom-1 h-1 w-1 rounded-full',
                      isToday ? 'bg-accent-contrast' : 'bg-accent',
                    )}
                  />
                )}
              </button>
            </div>
          )
        })}
      </div>

      <div className="border-t border-border pt-2.5 text-xs">
        <p className="font-medium text-foreground">{selectedDateLabel}</p>
        {selectedItems.length === 0 ? (
          <p className="mt-0.5 text-text-muted">{t('calendar.noDeadlines')}</p>
        ) : (
          <ul className="mt-1 space-y-1">
            {selectedItems.map((item) => (
              <li key={item.id} className="text-text-muted">
                <span className="font-medium text-foreground">{item.title}</span>
                {item.location !== '' && <span> · {item.location}</span>}
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}

export function MiniAcademicCalendarWidget(_props: WidgetComponentProps) {
  return <MiniAcademicCalendar />
}
