export type {
  MarkAllNotificationsReadResponse,
  NotificationCategory,
  NotificationItem,
  NotificationList,
  NotificationPreference,
  NotificationPreferencesResponse,
  NotificationUnreadCount,
  RealtimeTicket,
  UpdateNotificationPreferencesRequest,
} from '../../api/types.ts'

export const NOTIFICATION_CATEGORIES = [
  'assignment',
  'quiz',
  'grade',
  'announcement',
  'enrollment',
  'system',
] as const

export interface NotificationListParams {
  readonly unread_only?: boolean
  readonly category?: string
  readonly limit?: number
  readonly cursor?: string
}
