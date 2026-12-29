import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  getNotificationPreferencesApi,
  getUnreadNotificationCountApi,
  listNotificationsApi,
  markAllNotificationsReadApi,
  markNotificationReadApi,
  updateNotificationPreferencesApi,
} from '../api.ts'
import type {
  NotificationList,
  NotificationListParams,
  NotificationPreferencesResponse,
  NotificationUnreadCount,
  UpdateNotificationPreferencesRequest,
} from '../types.ts'
import { applyReadAllToList, applyReadToList } from '../utils/notificationUtils.ts'

export const notificationQueryKeys = {
  all: ['notifications'] as const,
  unreadCount: () => [...notificationQueryKeys.all, 'unread-count'] as const,
  popover: () => [...notificationQueryKeys.all, 'list', 'popover'] as const,
  list: (params: NotificationListParams) => [...notificationQueryKeys.all, 'list', params] as const,
  preferences: () => [...notificationQueryKeys.all, 'preferences'] as const,
}

export function useUnreadNotificationCountQuery(enabled: boolean) {
  return useQuery<NotificationUnreadCount, Error>({
    queryKey: notificationQueryKeys.unreadCount(),
    queryFn: ({ signal }) => getUnreadNotificationCountApi(signal),
    enabled,
    staleTime: 30_000,
  })
}

export function useNotificationPopoverQuery(enabled: boolean) {
  return useQuery<NotificationList, Error>({
    queryKey: notificationQueryKeys.popover(),
    queryFn: ({ signal }) => listNotificationsApi({ limit: 8 }, signal),
    enabled,
    staleTime: 15_000,
  })
}

export function useNotificationListQuery(params: NotificationListParams, enabled = true) {
  return useQuery<NotificationList, Error>({
    queryKey: notificationQueryKeys.list(params),
    queryFn: ({ signal }) => listNotificationsApi(params, signal),
    enabled,
    staleTime: 15_000,
  })
}

export function useNotificationPreferencesQuery(enabled = true) {
  return useQuery<NotificationPreferencesResponse, Error>({
    queryKey: notificationQueryKeys.preferences(),
    queryFn: ({ signal }) => getNotificationPreferencesApi(signal),
    enabled,
    staleTime: 60_000,
  })
}

export function useMarkNotificationReadMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: markNotificationReadApi,
    onSuccess: (updated) => {
      const readAt = updated.read_at ?? new Date().toISOString()
      const prevCount = queryClient.getQueryData<NotificationUnreadCount>(
        notificationQueryKeys.unreadCount(),
      )?.unread_count
      const nextCount = prevCount !== undefined ? Math.max(0, prevCount - 1) : 0
      queryClient.setQueryData<NotificationUnreadCount>(notificationQueryKeys.unreadCount(), {
        unread_count: nextCount,
      })
      queryClient.setQueryData<NotificationList>(notificationQueryKeys.popover(), (current) =>
        applyReadToList(current, updated.id, nextCount, readAt, false),
      )
      void queryClient.invalidateQueries({ queryKey: notificationQueryKeys.all })
    },
  })
}

export function useMarkAllNotificationsReadMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: markAllNotificationsReadApi,
    onSuccess: () => {
      const nowIso = new Date().toISOString()
      queryClient.setQueryData<NotificationUnreadCount>(notificationQueryKeys.unreadCount(), {
        unread_count: 0,
      })
      queryClient.setQueryData<NotificationList>(notificationQueryKeys.popover(), (current) =>
        applyReadAllToList(current, nowIso, false),
      )
      void queryClient.invalidateQueries({ queryKey: notificationQueryKeys.all })
    },
  })
}

export function useUpdateNotificationPreferencesMutation() {
  const queryClient = useQueryClient()
  return useMutation<NotificationPreferencesResponse, Error, UpdateNotificationPreferencesRequest>({
    mutationFn: updateNotificationPreferencesApi,
    onSuccess: (saved) => {
      queryClient.setQueryData(notificationQueryKeys.preferences(), saved)
    },
  })
}
