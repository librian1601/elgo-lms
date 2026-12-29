import { isRecord } from '../../../api/types.ts'
import { isNotificationItem } from '../guards.ts'
import type { NotificationItem, NotificationList } from '../types.ts'

/**
 * Formats an unread counter for the top-bar bell badge.
 * Returns null when <= 0 (badge hidden), "99+" when > 99, otherwise exact string.
 */
export function formatUnreadBadge(count: number): string | null {
  if (!Number.isFinite(count) || count <= 0) {
    return null
  }
  const normalized = Math.floor(count)
  if (normalized <= 0) {
    return null
  }
  return normalized > 99 ? '99+' : String(normalized)
}

/**
 * Validates that a notification link_url points strictly to an internal SPA
 * route starting with a single "/" (defending against open redirects,
 * protocol-relative URLs, javascript:/data: schemes, and backslash tricks).
 */
export function resolveSafeInternalLink(raw: string | undefined | null): string | null {
  if (typeof raw !== 'string') {
    return null
  }
  const trimmed = raw.trim()
  if (trimmed === '' || !trimmed.startsWith('/') || trimmed.startsWith('//')) {
    return null
  }
  if (/[\r\n\0\\]/.test(trimmed)) {
    return null
  }
  // Reject scheme-like prefixes hidden after leading slash tricks (e.g. "/\thttp:").
  if (/^\/[a-zA-Z][a-zA-Z0-9+.-]*:/.test(trimmed)) {
    return null
  }
  return trimmed
}

/** Inserts or updates a notification at the top of a cached NotificationList page. */
export function applyCreatedToList(
  current: NotificationList | undefined,
  created: NotificationItem,
  unreadCount: number,
  maxItems?: number,
): NotificationList | undefined {
  if (current === undefined) {
    return undefined
  }
  const withoutDup = current.items.filter((item) => item.id !== created.id)
  const merged = [created, ...withoutDup]
  const items = maxItems !== undefined ? merged.slice(0, maxItems) : merged
  return {
    ...current,
    items,
    unread_count: Math.max(0, unreadCount),
  }
}

/** Marks one notification read inside a cached NotificationList page. */
export function applyReadToList(
  current: NotificationList | undefined,
  notificationId: string,
  unreadCount: number,
  readAtIso: string,
  dropIfUnreadOnly = false,
): NotificationList | undefined {
  if (current === undefined) {
    return undefined
  }
  const items = dropIfUnreadOnly
    ? current.items.filter((item) => item.id !== notificationId)
    : current.items.map((item) =>
        item.id === notificationId
          ? { ...item, read_at: item.read_at ?? readAtIso }
          : item,
      )
  return {
    ...current,
    items,
    unread_count: Math.max(0, unreadCount),
  }
}

/** Marks all notifications read inside a cached NotificationList page. */
export function applyReadAllToList(
  current: NotificationList | undefined,
  readAtIso: string,
  dropIfUnreadOnly = false,
): NotificationList | undefined {
  if (current === undefined) {
    return undefined
  }
  const items = dropIfUnreadOnly
    ? []
    : current.items.map((item) => ({ ...item, read_at: item.read_at ?? readAtIso }))
  return {
    ...current,
    items,
    unread_count: 0,
  }
}

export type NotificationServerFrame =
  | { readonly type: 'connected' }
  | { readonly type: 'pong' }
  | { readonly type: 'error' }
  | {
      readonly type: 'notification.created'
      readonly notification: NotificationItem
      readonly unreadCount: number
    }
  | {
      readonly type: 'notification.read'
      readonly notificationId: string
      readonly unreadCount: number
    }
  | {
      readonly type: 'notification.read_all'
      readonly unreadCount: number
    }

export function parseNotificationServerFrame(raw: unknown): NotificationServerFrame | null {
  if (!isRecord(raw) || typeof raw['type'] !== 'string') {
    return null
  }
  const type = raw['type']
  if (type === 'connected' || type === 'pong' || type === 'error') {
    return { type }
  }
  const payload = raw['payload']
  if (!isRecord(payload)) {
    return null
  }
  if (type === 'notification.created') {
    if (isNotificationItem(payload['notification']) && typeof payload['unread_count'] === 'number') {
      return {
        type,
        notification: payload['notification'],
        unreadCount: payload['unread_count'],
      }
    }
    return null
  }
  if (type === 'notification.read') {
    if (typeof payload['notification_id'] === 'string' && typeof payload['unread_count'] === 'number') {
      return {
        type,
        notificationId: payload['notification_id'],
        unreadCount: payload['unread_count'],
      }
    }
    return null
  }
  if (type === 'notification.read_all') {
    if (typeof payload['unread_count'] === 'number') {
      return { type, unreadCount: payload['unread_count'] }
    }
    return null
  }
  return null
}

export function toNotificationSocketUrl(apiBaseUrl: string, path: string): string {
  const base = apiBaseUrl.trim()
  if (base.startsWith('https://')) {
    return `wss://${base.slice('https://'.length)}${path}`
  }
  if (base.startsWith('http://')) {
    return `ws://${base.slice('http://'.length)}${path}`
  }
  if (typeof window !== 'undefined') {
    const scheme = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    return `${scheme}//${window.location.host}${path}`
  }
  return `ws://localhost:8080${path}`
}
