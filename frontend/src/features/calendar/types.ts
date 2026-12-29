export type {
  CalendarCourseOption,
  CalendarEvent,
  CalendarEventList,
  CalendarEventSourceType,
  CalendarFeedTokenIssued,
  CalendarFeedTokenStatus,
} from '../../api/types.ts'

export const CALENDAR_SOURCE_TYPES = [
  'assignment_due',
  'quiz_open',
  'quiz_close',
  'attendance_session',
  'portal_agenda',
] as const

export interface CalendarEventsQueryParams {
  readonly from: string
  readonly to: string
  readonly courseId?: string
  readonly types?: readonly string[]
}
