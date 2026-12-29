import { apiRequest } from '../../api/client.ts'
import { API_BASE_URL, isEmptyPayload } from '../../api/types.ts'
import {
  isCalendarEventList,
  isCalendarFeedTokenIssued,
  isCalendarFeedTokenStatus,
} from './guards.ts'
import type {
  CalendarEventList,
  CalendarEventsQueryParams,
  CalendarFeedTokenIssued,
  CalendarFeedTokenStatus,
} from './types.ts'

export async function listCalendarEventsApi(
  params: CalendarEventsQueryParams,
  signal?: AbortSignal,
): Promise<CalendarEventList> {
  const search = new URLSearchParams()
  search.set('from', params.from)
  search.set('to', params.to)
  if (params.courseId !== undefined && params.courseId !== '') {
    search.set('course_id', params.courseId)
  }
  if (params.types !== undefined && params.types.length > 0) {
    search.set('types', params.types.join(','))
  }
  return apiRequest<CalendarEventList>(`/api/v1/calendar/events?${search.toString()}`, {
    method: 'GET',
    auth: true,
    signal,
    validate: isCalendarEventList,
  })
}

export async function getCalendarFeedTokenApi(
  signal?: AbortSignal,
): Promise<CalendarFeedTokenStatus> {
  return apiRequest<CalendarFeedTokenStatus>('/api/v1/calendar/feed-token', {
    method: 'GET',
    auth: true,
    signal,
    validate: isCalendarFeedTokenStatus,
  })
}

export async function rotateCalendarFeedTokenApi(): Promise<CalendarFeedTokenIssued> {
  return apiRequest<CalendarFeedTokenIssued>('/api/v1/calendar/feed-token', {
    method: 'POST',
    auth: true,
    validate: isCalendarFeedTokenIssued,
  })
}

export async function revokeCalendarFeedTokenApi(): Promise<void> {
  await apiRequest<undefined>('/api/v1/calendar/feed-token', {
    method: 'DELETE',
    auth: true,
    validate: isEmptyPayload,
  })
}

export function buildAbsoluteFeedUrl(feedPath: string): string {
  if (feedPath.startsWith('http://') || feedPath.startsWith('https://')) {
    return feedPath
  }
  const base = API_BASE_URL.trim()
  if (base.startsWith('http://') || base.startsWith('https://')) {
    return `${base.replace(/\/+$/, '')}${feedPath}`
  }
  if (typeof window !== 'undefined') {
    return `${window.location.origin}${feedPath}`
  }
  return feedPath
}
