import type { CalendarEvent, CalendarEventSourceType } from '../types.ts'

export interface MonthCell {
  readonly dateKey: string
  readonly year: number
  readonly month: number
  readonly day: number
  readonly inCurrentMonth: boolean
}

export function toLocalDateKey(date: Date): string {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

export function toDateKeyFromParts(year: number, monthIndex: number, day: number): string {
  const mm = String(monthIndex + 1).padStart(2, '0')
  const dd = String(day).padStart(2, '0')
  return `${year}-${mm}-${dd}`
}

/**
 * Computes inclusive YYYY-MM-DD query bounds covering the full Monday-first
 * calendar grid for `(year, monthIndex)` (including leading/trailing days so
 * adjacent month cells show their scheduled items too).
 */
export function monthGridRange(year: number, monthIndex: number): {
  readonly from: string
  readonly to: string
} {
  const cells = buildCalendarMonthGrid(year, monthIndex)
  const first = cells[0]
  const last = cells[cells.length - 1]
  if (first === undefined || last === undefined) {
    const start = toDateKeyFromParts(year, monthIndex, 1)
    return { from: start, to: start }
  }
  return { from: first.dateKey, to: last.dateKey }
}

/**
 * Builds a complete Monday-first grid (35 or 42 cells) for the given month.
 */
export function buildCalendarMonthGrid(year: number, monthIndex: number): readonly MonthCell[] {
  const firstOfMonth = new Date(year, monthIndex, 1)
  const leading = (firstOfMonth.getDay() + 6) % 7 // Monday = 0 .. Sunday = 6
  const daysInMonth = new Date(year, monthIndex + 1, 0).getDate()
  const totalCells = Math.ceil((leading + daysInMonth) / 7) * 7

  const cells: MonthCell[] = []
  for (let i = 0; i < totalCells; i += 1) {
    const dayOffset = i - leading + 1
    const date = new Date(year, monthIndex, dayOffset)
    cells.push({
      dateKey: toLocalDateKey(date),
      year: date.getFullYear(),
      month: date.getMonth(),
      day: date.getDate(),
      inCurrentMonth: date.getFullYear() === year && date.getMonth() === monthIndex,
    })
  }
  return cells
}

/** Groups calendar events by local YYYY-MM-DD key, preserving chronological order. */
export function groupCalendarEventsByDate(
  events: readonly CalendarEvent[],
): ReadonlyMap<string, readonly CalendarEvent[]> {
  const map = new Map<string, CalendarEvent[]>()
  for (const event of events) {
    const parsed = new Date(event.starts_at)
    if (Number.isNaN(parsed.getTime())) {
      continue
    }
    const key = toLocalDateKey(parsed)
    const bucket = map.get(key)
    if (bucket === undefined) {
      map.set(key, [event])
    } else {
      bucket.push(event)
    }
  }
  return map
}

/** Filters calendar events by active source types and optional course ID. */
export function filterCalendarEvents(
  events: readonly CalendarEvent[],
  selectedTypes: ReadonlySet<CalendarEventSourceType>,
  courseId: string,
): readonly CalendarEvent[] {
  return events.filter((event) => {
    if (selectedTypes.size > 0 && !selectedTypes.has(event.source_type)) {
      return false
    }
    if (courseId !== '' && event.course_id !== courseId) {
      return false
    }
    return true
  })
}

/** Computes upcoming date window `[today, today + days]` in YYYY-MM-DD format. */
export function upcomingWindowRange(days = 45, now: Date = new Date()): {
  readonly from: string
  readonly to: string
} {
  const start = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const end = new Date(now.getFullYear(), now.getMonth(), now.getDate() + days)
  return { from: toLocalDateKey(start), to: toLocalDateKey(end) }
}
