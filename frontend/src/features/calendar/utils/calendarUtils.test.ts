import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { CalendarEvent, CalendarEventSourceType } from '../types.ts'
import {
  buildCalendarMonthGrid,
  filterCalendarEvents,
  groupCalendarEventsByDate,
  monthGridRange,
  upcomingWindowRange,
} from './calendarUtils.ts'

function sampleEvent(overrides: Partial<CalendarEvent> = {}): CalendarEvent {
  return {
    id: 'assignment_due:a1',
    source_type: 'assignment_due',
    title: 'Tugas 1',
    description: 'Kumpulkan berkas PDF',
    starts_at: '2026-10-15T10:00:00Z',
    ends_at: null,
    all_day: false,
    course_id: 'course-1',
    course_title: 'Algoritma',
    activity_id: 'a1',
    link_url: '/courses/course-1/activities/a1',
    ...overrides,
  }
}

describe('buildCalendarMonthGrid & monthGridRange', () => {
  it('generates a complete Monday-first grid divisible by 7 with leading/trailing days', () => {
    // October 2026 starts on Thursday (3 leading days: Mon 28, Tue 29, Wed 30 Sep).
    const cells = buildCalendarMonthGrid(2026, 9) // 0-indexed month 9 = October
    assert.equal(cells.length % 7, 0)
    assert.equal(cells.length, 35)
    assert.equal(cells[0]?.dateKey, '2026-09-28')
    assert.equal(cells[0]?.inCurrentMonth, false)
    assert.equal(cells[3]?.dateKey, '2026-10-01')
    assert.equal(cells[3]?.inCurrentMonth, true)
    assert.equal(cells[cells.length - 1]?.dateKey, '2026-11-01')
    assert.equal(cells[cells.length - 1]?.inCurrentMonth, false)

    const range = monthGridRange(2026, 9)
    assert.deepEqual(range, { from: '2026-09-28', to: '2026-11-01' })
  })
})

describe('groupCalendarEventsByDate & filterCalendarEvents', () => {
  it('groups valid events by local date and skips invalid dates', () => {
    const e1 = sampleEvent({ id: 'e1', starts_at: '2026-10-15T09:00:00' })
    const e2 = sampleEvent({ id: 'e2', starts_at: '2026-10-15T14:00:00' })
    const e3 = sampleEvent({ id: 'e3', starts_at: '2026-10-20T10:00:00' })
    const invalid = sampleEvent({ id: 'bad', starts_at: 'not-a-date' })

    const grouped = groupCalendarEventsByDate([e1, e2, e3, invalid])
    assert.equal(grouped.get('2026-10-15')?.length, 2)
    assert.equal(grouped.get('2026-10-20')?.length, 1)
    assert.equal(grouped.size, 2)
  })

  it('filters by source type set and course ID cleanly', () => {
    const events: readonly CalendarEvent[] = [
      sampleEvent({ id: '1', source_type: 'assignment_due', course_id: 'c1' }),
      sampleEvent({ id: '2', source_type: 'quiz_open', course_id: 'c1' }),
      sampleEvent({ id: '3', source_type: 'attendance_session', course_id: 'c2' }),
      sampleEvent({ id: '4', source_type: 'portal_agenda', course_id: undefined }),
    ]

    const onlyQuizzes = filterCalendarEvents(
      events,
      new Set<CalendarEventSourceType>(['quiz_open', 'quiz_close']),
      '',
    )
    assert.deepEqual(
      onlyQuizzes.map((e) => e.id),
      ['2'],
    )

    const course1Only = filterCalendarEvents(events, new Set<CalendarEventSourceType>(), 'c1')
    assert.deepEqual(
      course1Only.map((e) => e.id),
      ['1', '2'],
    )

    const combined = filterCalendarEvents(
      events,
      new Set<CalendarEventSourceType>(['assignment_due', 'attendance_session']),
      'c2',
    )
    assert.deepEqual(
      combined.map((e) => e.id),
      ['3'],
    )
  })

  it('builds deterministic upcoming window ranges', () => {
    const range = upcomingWindowRange(30, new Date(2026, 9, 1))
    assert.deepEqual(range, { from: '2026-10-01', to: '2026-10-31' })
  })
})
