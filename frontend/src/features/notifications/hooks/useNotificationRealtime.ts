import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { API_BASE_URL, ApiError } from '../../../api/types.ts'
import { issueNotificationRealtimeTicketApi } from '../api.ts'
import type { NotificationList, NotificationUnreadCount } from '../types.ts'
import {
  applyCreatedToList,
  applyReadAllToList,
  applyReadToList,
  parseNotificationServerFrame,
  toNotificationSocketUrl,
} from '../utils/notificationUtils.ts'
import { notificationQueryKeys } from './useNotificationQueries.ts'

export type NotificationSocketState = 'stopped' | 'connecting' | 'live' | 'reconnecting' | 'offline'

const BASE_RETRY_MS = 2_000
const MAX_RETRY_MS = 30_000
const PING_INTERVAL_MS = 25_000
const PONG_TIMEOUT_MS = 10_000

/**
 * Maintains a lightweight authenticated WebSocket connection to
 * `/api/v1/ws/notifications` while the user is signed in, updating TanStack
 * Query caches in real time and tearing down cleanly on logout/unmount.
 */
export function useNotificationRealtime(enabled: boolean): NotificationSocketState {
  const queryClient = useQueryClient()
  const [state, setState] = useState<NotificationSocketState>('stopped')

  useEffect(() => {
    if (!enabled || typeof window === 'undefined' || typeof WebSocket === 'undefined') {
      return
    }

    let running = true
    let generation = 0
    let failures = 0
    let hadConnectedOnce = false
    let ws: WebSocket | null = null
    let retryTimer: number | undefined
    let pingTimer: number | undefined
    let awaitingPongSince: number | null = null

    const stopPing = (): void => {
      window.clearInterval(pingTimer)
      pingTimer = undefined
      awaitingPongSince = null
    }

    const abandon = (): void => {
      generation += 1
      window.clearTimeout(retryTimer)
      retryTimer = undefined
      stopPing()
      const current = ws
      ws = null
      if (current !== null) {
        current.onopen = null
        current.onmessage = null
        current.onclose = null
        current.onerror = null
        try {
          current.close(1000, 'client closing')
        } catch {
          // Ignore close errors on unopened sockets.
        }
      }
    }

    const scheduleRetry = (): void => {
      if (!running) {
        return
      }
      setState('reconnecting')
      window.clearTimeout(retryTimer)
      const base = Math.min(MAX_RETRY_MS, BASE_RETRY_MS * 2 ** failures)
      failures = Math.min(failures + 1, 8)
      const delay = Math.round(base * (0.8 + Math.random() * 0.4))
      retryTimer = window.setTimeout(() => {
        retryTimer = undefined
        void connect()
      }, delay)
    }

    const startPing = (): void => {
      stopPing()
      pingTimer = window.setInterval(() => {
        if (awaitingPongSince !== null && performance.now() - awaitingPongSince > PONG_TIMEOUT_MS) {
          abandon()
          if (running) {
            scheduleRetry()
          }
          return
        }
        if (ws !== null && ws.readyState === WebSocket.OPEN && awaitingPongSince === null) {
          try {
            ws.send(JSON.stringify({ type: 'ping' }))
            awaitingPongSince = performance.now()
          } catch {
            // onclose will schedule reconnect.
          }
        }
      }, PING_INTERVAL_MS)
    }

    const connect = async (): Promise<void> => {
      const gen = ++generation
      if (typeof navigator !== 'undefined' && !navigator.onLine) {
        setState('offline')
        return
      }
      setState(hadConnectedOnce || failures > 0 ? 'reconnecting' : 'connecting')

      let ticket
      try {
        ticket = await issueNotificationRealtimeTicketApi()
      } catch (error: unknown) {
        if (gen !== generation || !running) {
          return
        }
        if (error instanceof ApiError && (error.status === 401 || error.status === 403 || error.status === 503)) {
          running = false
          setState('stopped')
          return
        }
        scheduleRetry()
        return
      }
      if (gen !== generation || !running) {
        return
      }

      let socket: WebSocket
      try {
        socket = new WebSocket(toNotificationSocketUrl(API_BASE_URL, ticket.path), [
          ...ticket.subprotocols,
        ])
      } catch {
        scheduleRetry()
        return
      }
      ws = socket

      socket.onmessage = (event: MessageEvent<unknown>) => {
        if (gen !== generation || typeof event.data !== 'string') {
          return
        }
        let raw: unknown
        try {
          raw = JSON.parse(event.data)
        } catch {
          return
        }
        const frame = parseNotificationServerFrame(raw)
        if (frame === null) {
          return
        }
        if (frame.type === 'connected') {
          const reconnected = hadConnectedOnce
          hadConnectedOnce = true
          failures = 0
          setState('live')
          startPing()
          if (reconnected) {
            void queryClient.invalidateQueries({ queryKey: notificationQueryKeys.all })
          }
          return
        }
        if (frame.type === 'pong') {
          awaitingPongSince = null
          return
        }
        if (frame.type === 'notification.created') {
          queryClient.setQueryData<NotificationUnreadCount>(notificationQueryKeys.unreadCount(), {
            unread_count: frame.unreadCount,
          })
          queryClient.setQueryData<NotificationList>(notificationQueryKeys.popover(), (current) =>
            applyCreatedToList(current, frame.notification, frame.unreadCount, 8),
          )
          void queryClient.invalidateQueries({
            queryKey: [...notificationQueryKeys.all, 'list'],
          })
          return
        }
        if (frame.type === 'notification.read') {
          const readAt = new Date().toISOString()
          queryClient.setQueryData<NotificationUnreadCount>(notificationQueryKeys.unreadCount(), {
            unread_count: frame.unreadCount,
          })
          queryClient.setQueryData<NotificationList>(notificationQueryKeys.popover(), (current) =>
            applyReadToList(current, frame.notificationId, frame.unreadCount, readAt, false),
          )
          void queryClient.invalidateQueries({
            queryKey: [...notificationQueryKeys.all, 'list'],
          })
          return
        }
        if (frame.type === 'notification.read_all') {
          const readAt = new Date().toISOString()
          queryClient.setQueryData<NotificationUnreadCount>(notificationQueryKeys.unreadCount(), {
            unread_count: 0,
          })
          queryClient.setQueryData<NotificationList>(notificationQueryKeys.popover(), (current) =>
            applyReadAllToList(current, readAt, false),
          )
          void queryClient.invalidateQueries({
            queryKey: [...notificationQueryKeys.all, 'list'],
          })
        }
      }

      socket.onclose = () => {
        if (gen !== generation) {
          return
        }
        ws = null
        stopPing()
        if (!running) {
          return
        }
        if (typeof navigator !== 'undefined' && !navigator.onLine) {
          setState('offline')
        } else {
          scheduleRetry()
        }
      }

      socket.onerror = () => undefined
    }

    const handleOnline = (): void => {
      if (!running) {
        return
      }
      failures = 0
      abandon()
      void connect()
    }
    const handleOffline = (): void => {
      if (!running) {
        return
      }
      abandon()
      setState('offline')
    }

    window.addEventListener('online', handleOnline)
    window.addEventListener('offline', handleOffline)
    void connect()

    return () => {
      running = false
      window.removeEventListener('online', handleOnline)
      window.removeEventListener('offline', handleOffline)
      abandon()
    }
  }, [enabled, queryClient])

  return enabled ? state : 'stopped'
}
