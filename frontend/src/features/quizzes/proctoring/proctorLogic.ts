import type { ProctorServerFrame } from './protocol.ts'
import type {
  ProctorActionRecord,
  ProctorActionResponse,
  ProctorAttemptRow,
  ProctorSummaryCounts,
  QuizProctorSnapshot,
} from './types.ts'

export type ProctorFilter = 'all' | 'active' | 'offline' | 'submitted'

export interface ProctorFrameResult {
  readonly snapshot: QuizProctorSnapshot
  /** True when the frame refers to an attempt not yet present in the snapshot. */
  readonly needsRefresh: boolean
}

const MAX_RECENT_ACTIONS = 50

/** Recomputes summary metrics deterministically from the attempts list. */
export function recomputeProctorSummary(
  attempts: readonly ProctorAttemptRow[],
): ProctorSummaryCounts {
  let inProgress = 0
  let online = 0
  let offline = 0
  let submitted = 0
  for (const row of attempts) {
    if (row.status === 'in_progress') {
      inProgress += 1
      if (row.presence === 'online') {
        online += 1
      } else {
        offline += 1
      }
    } else {
      submitted += 1
    }
  }
  return {
    in_progress_count: inProgress,
    online_count: online,
    offline_count: offline,
    submitted_count: submitted,
  }
}

function prependAction(
  existing: readonly ProctorActionRecord[],
  incoming: ProctorActionRecord,
): ProctorActionRecord[] {
  if (existing.some((item) => item.id === incoming.id)) {
    return [...existing]
  }
  return [incoming, ...existing].slice(0, MAX_RECENT_ACTIONS)
}

/** Merges one realtime WS frame immutably into a proctoring snapshot. */
export function applyProctorFrame(
  snapshot: QuizProctorSnapshot,
  frame: ProctorServerFrame,
): ProctorFrameResult {
  switch (frame.type) {
    case 'connected':
    case 'pong':
    case 'error':
      return { snapshot, needsRefresh: false }

    case 'proctor.presence': {
      let found = false
      const attempts = snapshot.attempts.map((row) => {
        if (row.attempt_id !== frame.attemptId) {
          return row
        }
        found = true
        const presence = row.status === 'in_progress' ? frame.presence : 'offline'
        return {
          ...row,
          presence,
          tab_state: frame.tabState,
          disconnect_count: frame.disconnectCount,
          tab_hidden_count: frame.tabHiddenCount,
          ...(frame.lastSeenAt !== undefined ? { last_seen_at: frame.lastSeenAt } : {}),
        }
      })
      if (!found) {
        return { snapshot, needsRefresh: true }
      }
      return {
        snapshot: {
          ...snapshot,
          summary: recomputeProctorSummary(attempts),
          attempts,
        },
        needsRefresh: false,
      }
    }

    case 'proctor.progress': {
      let found = false
      const attempts = snapshot.attempts.map((row) => {
        if (row.attempt_id !== frame.attemptId) {
          return row
        }
        found = true
        return {
          ...row,
          answered_count: frame.answeredCount,
          total_questions: frame.totalQuestions,
          ...(frame.lastSavedAt !== undefined ? { last_saved_at: frame.lastSavedAt } : {}),
        }
      })
      if (!found) {
        return { snapshot, needsRefresh: true }
      }
      return {
        snapshot: {
          ...snapshot,
          attempts,
        },
        needsRefresh: false,
      }
    }

    case 'proctor.submitted': {
      let found = false
      const attempts = snapshot.attempts.map((row) => {
        if (row.attempt_id !== frame.attemptId) {
          return row
        }
        found = true
        return {
          ...row,
          status: frame.status,
          presence: 'offline' as const,
          ...(frame.submitReason !== undefined ? { submit_reason: frame.submitReason } : {}),
          ...(frame.submittedAt !== undefined ? { submitted_at: frame.submittedAt } : {}),
        }
      })
      if (!found) {
        return { snapshot, needsRefresh: true }
      }
      return {
        snapshot: {
          ...snapshot,
          summary: recomputeProctorSummary(attempts),
          attempts,
        },
        needsRefresh: false,
      }
    }

    case 'proctor.action': {
      let found = false
      const attempts = snapshot.attempts.map((row) => {
        if (row.attempt_id !== frame.attemptId) {
          return row
        }
        found = true
        const nextStatus = frame.status ?? row.status
        return {
          ...row,
          status: nextStatus,
          presence: nextStatus === 'in_progress' ? row.presence : ('offline' as const),
          ...(frame.deadlineAt !== undefined ? { deadline_at: frame.deadlineAt } : {}),
          ...(frame.submittedAt !== undefined ? { submitted_at: frame.submittedAt } : {}),
          ...(frame.action === 'force_submit' ? { submit_reason: 'instructor' } : {}),
        }
      })
      const existingActor = snapshot.recent_actions.find(
        (item) => item.actor_id === frame.actorId,
      )?.actor
      const syntheticActor =
        existingActor ??
        (frame.actorName !== undefined
          ? { id: frame.actorId, username: '', full_name: frame.actorName }
          : undefined)
      const actionRecord: ProctorActionRecord = {
        id: frame.actionId,
        quiz_id: frame.quizId,
        attempt_id: frame.attemptId,
        actor_id: frame.actorId,
        ...(syntheticActor !== undefined ? { actor: syntheticActor } : {}),
        action: frame.action,
        reason: frame.reason,
        delta_seconds: frame.deltaSeconds,
        created_at: frame.createdAt,
      }
      return {
        snapshot: {
          ...snapshot,
          summary: recomputeProctorSummary(attempts),
          attempts,
          recent_actions: prependAction(snapshot.recent_actions, actionRecord),
        },
        needsRefresh: !found,
      }
    }
  }
}

/** Applies a confirmed REST proctor action immediately into the cached snapshot. */
export function applyProctorActionResponse(
  snapshot: QuizProctorSnapshot,
  response: ProctorActionResponse,
): QuizProctorSnapshot {
  const attempts = snapshot.attempts.map((row) => {
    if (row.attempt_id !== response.attempt_id) {
      return row
    }
    return {
      ...row,
      status: response.status,
      presence: response.status === 'in_progress' ? row.presence : ('offline' as const),
      ...(response.deadline_at !== undefined ? { deadline_at: response.deadline_at } : {}),
      ...(response.submitted_at !== undefined ? { submitted_at: response.submitted_at } : {}),
      ...(response.action.action === 'force_submit' ? { submit_reason: 'instructor' } : {}),
    }
  })
  return {
    ...snapshot,
    summary: recomputeProctorSummary(attempts),
    attempts,
    recent_actions: prependAction(snapshot.recent_actions, response.action),
  }
}

/** Priority weight so proctors spot disconnected / tab-hidden active learners first. */
function rowPriority(row: ProctorAttemptRow): number {
  if (row.status !== 'in_progress') {
    return 3
  }
  if (row.presence === 'offline') {
    return 0
  }
  if (row.tab_state === 'hidden') {
    return 1
  }
  return 2
}

/** Filters and orders participants for the proctoring table. */
export function filterProctorAttempts(
  attempts: readonly ProctorAttemptRow[],
  filter: ProctorFilter,
  query: string,
): ProctorAttemptRow[] {
  const needle = query.trim().toLowerCase()
  const matched = attempts.filter((row) => {
    if (filter === 'active' && row.status !== 'in_progress') {
      return false
    }
    if (filter === 'offline' && (row.status !== 'in_progress' || row.presence !== 'offline')) {
      return false
    }
    if (filter === 'submitted' && row.status === 'in_progress') {
      return false
    }
    if (needle === '') {
      return true
    }
    const fullName = row.user?.full_name.toLowerCase() ?? ''
    const username = row.user?.username.toLowerCase() ?? ''
    const email = row.user?.email?.toLowerCase() ?? ''
    return (
      fullName.includes(needle) ||
      username.includes(needle) ||
      email.includes(needle) ||
      row.user_id.toLowerCase().includes(needle)
    )
  })

  return matched.toSorted((left, right) => {
    const prioDiff = rowPriority(left) - rowPriority(right)
    if (prioDiff !== 0) {
      return prioDiff
    }
    const leftName = left.user?.full_name ?? left.user_id
    const rightName = right.user?.full_name ?? right.user_id
    const nameDiff = leftName.localeCompare(rightName)
    if (nameDiff !== 0) {
      return nameDiff
    }
    return right.attempt_number - left.attempt_number
  })
}

export interface RemainingClock {
  readonly formatted: string
  readonly remainingMs: number
  readonly urgency: 'normal' | 'warning' | 'danger' | 'expired'
}

/** Formats remaining time against a server-calibrated epoch ms clock. */
export function computeRemainingClock(
  deadlineIso: string | undefined,
  serverNowMs: number,
): RemainingClock | null {
  if (deadlineIso === undefined) {
    return null
  }
  const deadlineMs = Date.parse(deadlineIso)
  if (Number.isNaN(deadlineMs)) {
    return null
  }
  const remainingMs = Math.max(0, deadlineMs - serverNowMs)
  const totalSeconds = Math.ceil(remainingMs / 1_000)
  const hours = Math.floor(totalSeconds / 3_600)
  const minutes = Math.floor((totalSeconds % 3_600) / 60)
  const seconds = totalSeconds % 60
  const pad = (n: number): string => String(n).padStart(2, '0')
  const formatted =
    hours > 0 ? `${hours}:${pad(minutes)}:${pad(seconds)}` : `${pad(minutes)}:${pad(seconds)}`
  const urgency: RemainingClock['urgency'] =
    remainingMs <= 0
      ? 'expired'
      : remainingMs <= 60_000
        ? 'danger'
        : remainingMs <= 300_000
          ? 'warning'
          : 'normal'
  return { formatted, remainingMs, urgency }
}
