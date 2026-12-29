import { isRecord } from '../../api/types.ts'
import type {
  MarkAllNotificationsReadResponse,
  NotificationCategory,
  NotificationItem,
  NotificationList,
  NotificationPreference,
  NotificationPreferencesResponse,
  NotificationUnreadCount,
  RealtimeTicket,
} from './types.ts'

export function isNotificationCategory(value: unknown): value is NotificationCategory {
  return (
    value === 'assignment' ||
    value === 'quiz' ||
    value === 'grade' ||
    value === 'announcement' ||
    value === 'enrollment' ||
    value === 'system'
  )
}

export function isNotificationItem(value: unknown): value is NotificationItem {
  if (!isRecord(value)) {
    return false
  }
  const readAt = value['read_at']
  return (
    typeof value['id'] === 'string' &&
    isNotificationCategory(value['category']) &&
    typeof value['event_type'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['body'] === 'string' &&
    typeof value['link_url'] === 'string' &&
    isRecord(value['metadata']) &&
    (readAt === undefined || readAt === null || typeof readAt === 'string') &&
    typeof value['created_at'] === 'string'
  )
}

export function isNotificationList(value: unknown): value is NotificationList {
  if (!isRecord(value)) {
    return false
  }
  const nextCursor = value['next_cursor']
  return (
    Array.isArray(value['items']) &&
    value['items'].every(isNotificationItem) &&
    typeof value['unread_count'] === 'number' &&
    (nextCursor === undefined || typeof nextCursor === 'string')
  )
}

export function isNotificationUnreadCount(value: unknown): value is NotificationUnreadCount {
  return isRecord(value) && typeof value['unread_count'] === 'number'
}

export function isMarkAllNotificationsReadResponse(
  value: unknown,
): value is MarkAllNotificationsReadResponse {
  return (
    isRecord(value) &&
    typeof value['updated_count'] === 'number' &&
    typeof value['unread_count'] === 'number'
  )
}

export function isNotificationPreference(value: unknown): value is NotificationPreference {
  if (!isRecord(value)) {
    return false
  }
  const updatedAt = value['updated_at']
  return (
    isNotificationCategory(value['category']) &&
    typeof value['in_app_enabled'] === 'boolean' &&
    typeof value['email_enabled'] === 'boolean' &&
    (updatedAt === undefined || typeof updatedAt === 'string')
  )
}

export function isNotificationPreferencesResponse(
  value: unknown,
): value is NotificationPreferencesResponse {
  if (!isRecord(value)) {
    return false
  }
  return (
    Array.isArray(value['items']) &&
    value['items'].every(isNotificationPreference) &&
    typeof value['smtp_enabled'] === 'boolean'
  )
}

export function isRealtimeTicket(value: unknown): value is RealtimeTicket {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['ticket'] === 'string' &&
    typeof value['expires_at'] === 'string' &&
    typeof value['path'] === 'string' &&
    Array.isArray(value['subprotocols']) &&
    value['subprotocols'].every((item): item is string => typeof item === 'string')
  )
}
