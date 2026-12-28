/*
 * The live exam WebSocket protocol, as served by backend/internal/platform/realtime
 * (message.go) and the quiz module (realtime.go). It is not part of the OpenAPI
 * contract, so frames are typed here and every incoming one is checked.
 *
 * Every frame is one JSON text message: {type, room?, payload?, server_time?}.
 */
import { isRecord } from '../../../api/types.ts'
import type { AnswerInput } from '../types.ts'

/** Reasons of an exam.force_submit; anything else is reported as 'other'. */
export type ForceSubmitReason = 'time_expired' | 'instructor' | 'submitted' | 'other'

export type PresenceEvent = 'tab_hidden' | 'tab_visible'

interface FrameBase {
  readonly room?: string
  /** server_time in epoch milliseconds, or null if absent or unreadable. */
  readonly serverTimeMs: number | null
}

export type ServerFrame =
  | (FrameBase & {
      readonly type: 'connected'
      readonly connectionId: string
      readonly rooms: readonly string[]
    })
  | (FrameBase & { readonly type: 'pong' })
  | (FrameBase & {
      readonly type: 'timer.sync'
      readonly deadlineAtMs: number
      readonly remainingMs: number
    })
  | (FrameBase & {
      readonly type: 'exam.force_submit'
      readonly reason: ForceSubmitReason
      readonly attemptId: string
    })
  | (FrameBase & {
      readonly type: 'exam.attempt_deleted'
      readonly reason: string
      readonly attemptId: string
    })
  | (FrameBase & {
      readonly type: 'autosave.ack'
      readonly questionId: string
      readonly seq: number
      readonly savedAt: string
    })
  | (FrameBase & { readonly type: 'error'; readonly code: string; readonly message: string })

/** Client frames. The autosave payload is exactly one AnswerInput of the REST API. */
export type ClientFrame =
  | { readonly type: 'ping'; readonly room?: string }
  | { readonly type: 'autosave'; readonly room: string; readonly payload: AnswerInput }
  | {
      readonly type: 'presence.event'
      readonly room: string
      readonly payload: { readonly event: PresenceEvent }
    }

/** The private room of one attempt, as realtime.AttemptRoom names it. */
export function attemptRoom(attemptId: string): string {
  return `attempt:${attemptId}`
}

export function encodeClientFrame(frame: ClientFrame): string {
  return JSON.stringify(frame)
}

function timestamp(value: unknown): number | null {
  if (typeof value !== 'string') {
    return null
  }
  const parsed = Date.parse(value)
  return Number.isNaN(parsed) ? null : parsed
}

function forceReason(value: unknown): ForceSubmitReason {
  return value === 'time_expired' || value === 'instructor' || value === 'submitted'
    ? value
    : 'other'
}

/** Reads one incoming frame; null for anything this client does not understand. */
export function parseServerFrame(raw: unknown): ServerFrame | null {
  if (!isRecord(raw) || typeof raw['type'] !== 'string') {
    return null
  }
  const room = typeof raw['room'] === 'string' ? raw['room'] : undefined
  const base: FrameBase = {
    ...(room !== undefined ? { room } : {}),
    serverTimeMs: timestamp(raw['server_time']),
  }
  const payload = isRecord(raw['payload']) ? raw['payload'] : {}

  switch (raw['type']) {
    case 'connected': {
      const rooms = payload['rooms']
      return {
        ...base,
        type: 'connected',
        connectionId: typeof payload['connection_id'] === 'string' ? payload['connection_id'] : '',
        rooms: Array.isArray(rooms) ? rooms.filter((item) => typeof item === 'string') : [],
      }
    }
    case 'pong':
      return { ...base, type: 'pong' }
    case 'timer.sync': {
      const deadlineAtMs = timestamp(payload['deadline_at'])
      const remainingMs = payload['remaining_ms']
      if (deadlineAtMs === null || typeof remainingMs !== 'number') {
        return null
      }
      return { ...base, type: 'timer.sync', deadlineAtMs, remainingMs }
    }
    case 'exam.force_submit': {
      const attemptId = payload['attempt_id']
      if (typeof attemptId !== 'string') {
        return null
      }
      return { ...base, type: 'exam.force_submit', reason: forceReason(payload['reason']), attemptId }
    }
    case 'exam.attempt_deleted': {
      const attemptId = payload['attempt_id']
      if (typeof attemptId !== 'string') {
        return null
      }
      return {
        ...base,
        type: 'exam.attempt_deleted',
        reason: typeof payload['reason'] === 'string' ? payload['reason'] : 'deleted',
        attemptId,
      }
    }
    case 'autosave.ack': {
      const questionId = payload['question_id']
      const seq = payload['seq']
      if (typeof questionId !== 'string' || typeof seq !== 'number') {
        return null
      }
      const savedAt = typeof payload['saved_at'] === 'string' ? payload['saved_at'] : ''
      return { ...base, type: 'autosave.ack', questionId, seq, savedAt }
    }
    case 'error':
      return {
        ...base,
        type: 'error',
        code: typeof payload['code'] === 'string' ? payload['code'] : 'unknown',
        message: typeof payload['message'] === 'string' ? payload['message'] : '',
      }
    default:
      return null
  }
}

/**
 * The socket URL of a ticket: the ticket's path on the API server, with ws or
 * wss for http or https. Paths are appended the way REST paths are.
 */
export function toSocketUrl(apiBaseUrl: string, path: string): string {
  const url = new URL(`${apiBaseUrl}${path}`, window.location.href)
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
  return url.toString()
}
