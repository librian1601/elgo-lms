import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useMemo, useState } from 'react'
import { cn } from '../../ui/cn.ts'
import type { WidgetComponentProps } from '../../../core/widgets/widgetRegistry.ts'

const WEEKDAY_LABELS = ['Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa', 'Su'] as const

const MONTH_YEAR_FORMATTER = new Intl.DateTimeFormat('en-US', {
  month: 'long',
  year: 'numeric',
})

const SELECTED_DATE_FORMATTER = new Intl.DateTimeFormat('en-US', {
  weekday: 'short',
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})

const ACADEMIC_NOTES: Readonly<Record<string, string>> = {
  '2026-12-07': 'Reading week & final review begins',
  '2026-12-11': 'Final assignment submission deadline',
  '2026-12-14': 'Realtime final examination window opens',
  '2026-12-28': 'Semester gradebook publication',
}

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

export function MiniAcademicCalendarWidget(_props: WidgetComponentProps) {
  const today = useMemo(() => getTodayParts(), [])

  const [cursor, setCursor] = useState<MonthCursor>(() => ({
    year: today.year,
    month: today.month,
  }))
  const [selectedKey, setSelectedKey] = useState<string>(() => today.key)

  const monthLabel = useMemo(
    () => MONTH_YEAR_FORMATTER.format(new Date(cursor.year, cursor.month, 1)),
    [cursor.month, cursor.year],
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

  const selectedDateLabel = useMemo(() => {
    const parsed = new Date(`${selectedKey}T00:00:00`)
    if (Number.isNaN(parsed.getTime())) {
      return selectedKey
    }
    return SELECTED_DATE_FORMATTER.format(parsed)
  }, [selectedKey])

  const selectedNote = ACADEMIC_NOTES[selectedKey]

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <p className="text-sm font-medium text-foreground">{monthLabel}</p>

        <div className="flex items-center gap-1">
          {!isViewingCurrentMonth && (
            <button
              type="button"
              onClick={jumpToToday}
              className="mr-1 cursor-pointer rounded-sm px-2 py-1 text-xs font-medium text-accent-foreground transition-colors hover:bg-accent-soft focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
            >
              Today
            </button>
          )}
          <button
            type="button"
            onClick={goToPreviousMonth}
            aria-label="Previous month"
            className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <ChevronLeft className="h-4 w-4" aria-hidden="true" />
          </button>
          <button
            type="button"
            onClick={goToNextMonth}
            aria-label="Next month"
            className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <ChevronRight className="h-4 w-4" aria-hidden="true" />
          </button>
        </div>
      </div>

      <div className="grid grid-cols-7 gap-y-1 text-center" role="grid" aria-label={monthLabel}>
        {WEEKDAY_LABELS.map((weekday) => (
          <div key={weekday} role="columnheader" className="py-1 text-xs font-medium text-text-muted">
            {weekday}
          </div>
        ))}

        {cells.map((day, index) => {
          if (day === null) {
            return <div key={`empty-${cursor.year}-${cursor.month}-${index}`} aria-hidden="true" />
          }

          const dateKey = toDateKey(cursor.year, cursor.month, day)
          const isToday = dateKey === today.key
          const isSelected = dateKey === selectedKey
          const hasNote = ACADEMIC_NOTES[dateKey] !== undefined

          return (
            <div key={dateKey} role="gridcell" className="flex items-center justify-center">
              <button
                type="button"
                onClick={() => setSelectedKey(dateKey)}
                aria-current={isToday ? 'date' : undefined}
                aria-pressed={isSelected}
                aria-label={`${day} ${monthLabel}${hasNote ? `, ${ACADEMIC_NOTES[dateKey]}` : ''}`}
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
                {hasNote && (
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
        <p className="mt-0.5 text-text-muted">
          {selectedNote ?? 'No scheduled academic deadlines.'}
        </p>
      </div>
    </div>
  )
}
