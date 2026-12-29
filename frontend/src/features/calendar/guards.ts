import { isRecord } from '../../api/types.ts'
import type {
  CalendarCourseOption,
  CalendarEvent,
  CalendarEventList,
  CalendarEventSourceType,
  CalendarFeedTokenIssued,
  CalendarFeedTokenStatus,
} from './types.ts'

export function isCalendarEventSourceType(value: unknown): value is CalendarEventSourceType {
  return (
    value === 'assignment_due' ||
    value === 'quiz_open' ||
    value === 'quiz_close' ||
    value === 'attendance_session' ||
    value === 'portal_agenda'
  )
}

export function isCalendarEvent(value: unknown): value is CalendarEvent {
  if (!isRecord(value)) {
    return false
  }
  const endsAt = value['ends_at']
  const courseId = value['course_id']
  const courseTitle = value['course_title']
  const activityId = value['activity_id']
  return (
    typeof value['id'] === 'string' &&
    isCalendarEventSourceType(value['source_type']) &&
    typeof value['title'] === 'string' &&
    typeof value['description'] === 'string' &&
    typeof value['starts_at'] === 'string' &&
    (endsAt === undefined || endsAt === null || typeof endsAt === 'string') &&
    typeof value['all_day'] === 'boolean' &&
    (courseId === undefined || typeof courseId === 'string') &&
    (courseTitle === undefined || typeof courseTitle === 'string') &&
    (activityId === undefined || typeof activityId === 'string') &&
    typeof value['link_url'] === 'string'
  )
}

export function isCalendarCourseOption(value: unknown): value is CalendarCourseOption {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['code'] === 'string' &&
    typeof value['title'] === 'string'
  )
}

export function isCalendarEventList(value: unknown): value is CalendarEventList {
  return (
    isRecord(value) &&
    typeof value['from'] === 'string' &&
    typeof value['to'] === 'string' &&
    Array.isArray(value['items']) &&
    value['items'].every(isCalendarEvent) &&
    Array.isArray(value['courses']) &&
    value['courses'].every(isCalendarCourseOption)
  )
}

export function isCalendarFeedTokenStatus(value: unknown): value is CalendarFeedTokenStatus {
  if (!isRecord(value)) {
    return false
  }
  const createdAt = value['created_at']
  const updatedAt = value['updated_at']
  return (
    typeof value['has_token'] === 'boolean' &&
    (createdAt === undefined || typeof createdAt === 'string') &&
    (updatedAt === undefined || typeof updatedAt === 'string')
  )
}

export function isCalendarFeedTokenIssued(value: unknown): value is CalendarFeedTokenIssued {
  return (
    isRecord(value) &&
    typeof value['token'] === 'string' &&
    typeof value['feed_url'] === 'string' &&
    typeof value['created_at'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}
