import { apiRequest } from '../../api/client.ts'
import {
  isMarkAllNotificationsReadResponse,
  isNotificationItem,
  isNotificationList,
  isNotificationPreferencesResponse,
  isNotificationUnreadCount,
  isRealtimeTicket,
} from './guards.ts'
import type {
  MarkAllNotificationsReadResponse,
  NotificationItem,
  NotificationList,
  NotificationListParams,
  NotificationPreferencesResponse,
  NotificationUnreadCount,
  RealtimeTicket,
  UpdateNotificationPreferencesRequest,
} from './types.ts'

export async function listNotificationsApi(
  params: NotificationListParams = {},
  signal?: AbortSignal,
): Promise<NotificationList> {
  const search = new URLSearchParams()
  if (params.unread_only === true) {
    search.set('unread_only', 'true')
  }
  if (params.category !== undefined && params.category !== '') {
    search.set('category', params.category)
  }
  if (params.limit !== undefined) {
    search.set('limit', String(params.limit))
  }
  if (params.cursor !== undefined && params.cursor !== '') {
    search.set('cursor', params.cursor)
  }
  const suffix = search.size > 0 ? `?${search.toString()}` : ''
  return apiRequest<NotificationList>(`/api/v1/notifications${suffix}`, {
    method: 'GET',
    auth: true,
    signal,
    validate: isNotificationList,
  })
}

export async function getUnreadNotificationCountApi(
  signal?: AbortSignal,
): Promise<NotificationUnreadCount> {
  return apiRequest<NotificationUnreadCount>('/api/v1/notifications/unread-count', {
    method: 'GET',
    auth: true,
    signal,
    validate: isNotificationUnreadCount,
  })
}

export async function markNotificationReadApi(id: string): Promise<NotificationItem> {
  return apiRequest<NotificationItem>(`/api/v1/notifications/${encodeURIComponent(id)}/read`, {
    method: 'POST',
    auth: true,
    validate: isNotificationItem,
  })
}

export async function markAllNotificationsReadApi(): Promise<MarkAllNotificationsReadResponse> {
  return apiRequest<MarkAllNotificationsReadResponse>('/api/v1/notifications/read-all', {
    method: 'POST',
    auth: true,
    validate: isMarkAllNotificationsReadResponse,
  })
}

export async function getNotificationPreferencesApi(
  signal?: AbortSignal,
): Promise<NotificationPreferencesResponse> {
  return apiRequest<NotificationPreferencesResponse>('/api/v1/notifications/preferences', {
    method: 'GET',
    auth: true,
    signal,
    validate: isNotificationPreferencesResponse,
  })
}

export async function updateNotificationPreferencesApi(
  body: UpdateNotificationPreferencesRequest,
): Promise<NotificationPreferencesResponse> {
  return apiRequest<NotificationPreferencesResponse>('/api/v1/notifications/preferences', {
    method: 'PUT',
    auth: true,
    jsonBody: body,
    validate: isNotificationPreferencesResponse,
  })
}

export async function issueNotificationRealtimeTicketApi(): Promise<RealtimeTicket> {
  return apiRequest<RealtimeTicket>('/api/v1/notifications/realtime-ticket', {
    method: 'POST',
    auth: true,
    validate: isRealtimeTicket,
  })
}
