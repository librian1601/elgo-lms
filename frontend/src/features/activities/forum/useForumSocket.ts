import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useAuthStore } from '../../../core/auth/index.ts'
import { ForumSocket } from './forumSocket.ts'
import type { ForumConnectionState } from './forumSocket.ts'
import type { ForumEventFrame } from './protocol.ts'
import { forumKeys } from './useForumQueries.ts'

export interface UseForumSocketOptions {
  readonly enabled?: boolean
  /** When viewing a specific thread, also refreshes its detail & replies. */
  readonly threadId?: string
  readonly onActiveThreadDeleted?: () => void
}

export interface UseForumSocketResult {
  readonly connectionState: ForumConnectionState
  readonly fallbackPolling: boolean
  readonly reconnectNow: () => void
}

/**
 * Keeps a live WebSocket subscription to `/api/v1/ws/forums/{forumId}` and
 * invalidates affected TanStack Query caches whenever threads or replies
 * change. Falls back to periodic polling when disconnected or offline.
 */
export function useForumSocket(
  forumId: string,
  options?: UseForumSocketOptions,
): UseForumSocketResult {
  const queryClient = useQueryClient()
  const viewerId = useAuthStore((state) => state.user?.id ?? null)
  const enabled = (options?.enabled ?? true) && viewerId !== null && forumId !== ''
  const activeThreadId = options?.threadId
  const onActiveThreadDeleted = options?.onActiveThreadDeleted

  const onDeletedRef = useRef(onActiveThreadDeleted)
  useEffect(() => {
    onDeletedRef.current = onActiveThreadDeleted
  }, [onActiveThreadDeleted])

  const socketRef = useRef<ForumSocket | null>(null)
  const [socketState, setSocketState] = useState<ForumConnectionState>('connecting')

  const refreshAll = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: forumKeys.threadsRoot(forumId) })
    if (activeThreadId !== undefined) {
      void queryClient.invalidateQueries({ queryKey: forumKeys.thread(activeThreadId) })
      void queryClient.invalidateQueries({ queryKey: forumKeys.postsRoot(activeThreadId) })
    }
  }, [activeThreadId, forumId, queryClient])

  const handleEvent = useCallback(
    (event: ForumEventFrame) => {
      if (event.forumId !== forumId) {
        return
      }
      void queryClient.invalidateQueries({ queryKey: forumKeys.threadsRoot(forumId) })

      if (activeThreadId === undefined || event.threadId !== activeThreadId) {
        return
      }
      if (event.type === 'forum.thread_deleted') {
        onDeletedRef.current?.()
        return
      }
      void queryClient.invalidateQueries({ queryKey: forumKeys.thread(activeThreadId) })
      if (
        event.type === 'forum.post_created' ||
        event.type === 'forum.post_updated' ||
        event.type === 'forum.post_deleted'
      ) {
        void queryClient.invalidateQueries({ queryKey: forumKeys.postsRoot(activeThreadId) })
      }
    },
    [activeThreadId, forumId, queryClient],
  )

  useEffect(() => {
    if (!enabled) {
      return
    }
    const socket = new ForumSocket(forumId, {
      onState: setSocketState,
      onEvent: handleEvent,
      onReconnected: refreshAll,
    })
    socketRef.current = socket
    socket.start()

    const handleOnline = () => {
      socket.reconnectNow()
      refreshAll()
    }
    const handleOffline = () => {
      socket.goOffline()
    }
    window.addEventListener('online', handleOnline)
    window.addEventListener('offline', handleOffline)

    return () => {
      window.removeEventListener('online', handleOnline)
      window.removeEventListener('offline', handleOffline)
      socket.stop()
      if (socketRef.current === socket) {
        socketRef.current = null
      }
    }
  }, [enabled, forumId, handleEvent, refreshAll])

  const reconnectNow = useCallback(() => {
    socketRef.current?.reconnectNow()
    refreshAll()
  }, [refreshAll])

  const connectionState: ForumConnectionState = enabled ? socketState : 'stopped'
  const fallbackPolling =
    enabled && (connectionState === 'reconnecting' || connectionState === 'offline')

  return {
    connectionState,
    fallbackPolling,
    reconnectNow,
  }
}
