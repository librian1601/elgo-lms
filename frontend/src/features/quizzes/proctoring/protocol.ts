import type {
  ProctorActionKind,
  ProctorAttemptStatus,
  ProctorPresenceStatus,
  ProctorTabState,
} from './types.ts'

interface FrameBase {
  readonly room?: string
  readonly serverTimeMs: number | null
}

export type ProctorServerFrame =
  | (FrameBase & {
      readonly type: 'connected'
      readonly connectionId: string
      readonly rooms: readonly string[]
    })
  | (FrameBase & { readonly type: 'pong' })
  | (FrameBase & {
      readonly type: 'proctor.presence'
      readonly attemptId: string
      readonly userId: string
      readonly presence: ProctorPresenceStatus
      readonly tabState: ProctorTabState
      readonly disconnectCount: number
      readonly tabHiddenCount: number
      readonly lastSeenAt?: string
    })
  | (FrameBase & {
      readonly type: 'proctor.progress'
      readonly attemptId: string
      readonly userId: string
      readonly answeredCount: number
      readonly totalQuestions: number
      readonly lastSavedAt?: string
    })
  | (FrameBase & {
      readonly type: 'proctor.submitted'
      readonly attemptId: string
      readonly userId: string
      readonly status: ProctorAttemptStatus
      readonly submitReason?: string
      readonly submittedAt?: string
    })
  | (FrameBase & {
      readonly type: 'proctor.action'
      readonly actionId: string
      readonly quizId: string
      readonly attemptId: string
      readonly actorId: string
      readonly actorName?: string
      readonly action: ProctorActionKind
      readonly reason: string
      readonly deltaSeconds: number
      readonly deadlineAt?: string
      readonly status?: ProctorAttemptStatus
      readonly submittedAt?: string
      readonly createdAt: string
    })
  | (FrameBase & {
      readonly type: 'error'
      readonly code: string
      readonly message: string
    })

const VALID_STATUSES: ReadonlySet<string> = new Set<ProctorAttemptStatus>([
  'in_progress',
  'submitted',
  'auto_submitted',
  'grading',
  'graded',
])

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function parseTimestamp(value: unknown): number | null {
  if (typeof value !== 'string') {
    return null
  }
  const parsed = Date.parse(value)
  return Number.isNaN(parsed) ? null : parsed
}

function asAttemptStatus(value: unknown): ProctorAttemptStatus | null {
  return typeof value === 'string' && VALID_STATUSES.has(value)
    ? (value as ProctorAttemptStatus)
    : null
}

function asNumber(value: unknown): number | null {
  return typeof value === 'number' && Number.isFinite(value) ? value : null
}

/** Parses one incoming WebSocket JSON frame on the proctoring room. */
export function parseProctorFrame(raw: unknown): ProctorServerFrame | null {
  if (!isPlainRecord(raw) || typeof raw['type'] !== 'string') {
    return null
  }
  const room = typeof raw['room'] === 'string' ? raw['room'] : undefined
  const base: FrameBase = {
    ...(room !== undefined ? { room } : {}),
    serverTimeMs: parseTimestamp(raw['server_time']),
  }
  const payload = isPlainRecord(raw['payload']) ? raw['payload'] : {}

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

    case 'proctor.presence': {
      const attemptId = payload['attempt_id']
      const userId = payload['user_id']
      const presence = payload['presence']
      const tabState = payload['tab_state']
      const disconnectCount = asNumber(payload['disconnect_count'])
      const tabHiddenCount = asNumber(payload['tab_hidden_count'])
      if (
        typeof attemptId !== 'string' ||
        typeof userId !== 'string' ||
        (presence !== 'online' && presence !== 'offline') ||
        (tabState !== 'visible' && tabState !== 'hidden') ||
        disconnectCount === null ||
        tabHiddenCount === null
      ) {
        return null
      }
      const lastSeenAt =
        typeof payload['last_seen_at'] === 'string' ? payload['last_seen_at'] : undefined
      return {
        ...base,
        type: 'proctor.presence',
        attemptId,
        userId,
        presence,
        tabState,
        disconnectCount,
        tabHiddenCount,
        ...(lastSeenAt !== undefined ? { lastSeenAt } : {}),
      }
    }

    case 'proctor.progress': {
      const attemptId = payload['attempt_id']
      const userId = payload['user_id']
      const answeredCount = asNumber(payload['answered_count'])
      const totalQuestions = asNumber(payload['total_questions'])
      if (
        typeof attemptId !== 'string' ||
        typeof userId !== 'string' ||
        answeredCount === null ||
        totalQuestions === null
      ) {
        return null
      }
      const lastSavedAt =
        typeof payload['last_saved_at'] === 'string' ? payload['last_saved_at'] : undefined
      return {
        ...base,
        type: 'proctor.progress',
        attemptId,
        userId,
        answeredCount,
        totalQuestions,
        ...(lastSavedAt !== undefined ? { lastSavedAt } : {}),
      }
    }

    case 'proctor.submitted': {
      const attemptId = payload['attempt_id']
      const userId = payload['user_id']
      const status = asAttemptStatus(payload['status'])
      if (typeof attemptId !== 'string' || typeof userId !== 'string' || status === null) {
        return null
      }
      const submitReason =
        typeof payload['submit_reason'] === 'string' ? payload['submit_reason'] : undefined
      const submittedAt =
        typeof payload['submitted_at'] === 'string' ? payload['submitted_at'] : undefined
      return {
        ...base,
        type: 'proctor.submitted',
        attemptId,
        userId,
        status,
        ...(submitReason !== undefined ? { submitReason } : {}),
        ...(submittedAt !== undefined ? { submittedAt } : {}),
      }
    }

    case 'proctor.action': {
      const actionId = payload['action_id']
      const quizId = payload['quiz_id']
      const attemptId = payload['attempt_id']
      const actorId = payload['actor_id']
      const action = payload['action']
      const deltaSeconds = asNumber(payload['delta_seconds'])
      const createdAt = payload['created_at']
      if (
        typeof actionId !== 'string' ||
        typeof quizId !== 'string' ||
        typeof attemptId !== 'string' ||
        typeof actorId !== 'string' ||
        (action !== 'force_submit' && action !== 'extend_time') ||
        deltaSeconds === null ||
        typeof createdAt !== 'string'
      ) {
        return null
      }
      const actorName =
        typeof payload['actor_name'] === 'string' && payload['actor_name'] !== ''
          ? payload['actor_name']
          : undefined
      const reason = typeof payload['reason'] === 'string' ? payload['reason'] : ''
      const deadlineAt =
        typeof payload['deadline_at'] === 'string' ? payload['deadline_at'] : undefined
      const status = asAttemptStatus(payload['status'])
      const submittedAt =
        typeof payload['submitted_at'] === 'string' ? payload['submitted_at'] : undefined
      return {
        ...base,
        type: 'proctor.action',
        actionId,
        quizId,
        attemptId,
        actorId,
        ...(actorName !== undefined ? { actorName } : {}),
        action,
        reason,
        deltaSeconds,
        ...(deadlineAt !== undefined ? { deadlineAt } : {}),
        ...(status !== null ? { status } : {}),
        ...(submittedAt !== undefined ? { submittedAt } : {}),
        createdAt,
      }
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
