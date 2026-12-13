import { isRecord } from '../../../api/types.ts'
import { isAttemptStatus } from '../guards.ts'
import type {
  ProctorActionKind,
  ProctorActionRecord,
  ProctorActionResponse,
  ProctorAttemptRow,
  ProctorParticipant,
  ProctorPresenceStatus,
  ProctorSummaryCounts,
  ProctorTabState,
  QuizProctorSnapshot,
} from './types.ts'

const PRESENCE_STATUSES: ReadonlySet<string> = new Set<ProctorPresenceStatus>(['online', 'offline'])
const TAB_STATES: ReadonlySet<string> = new Set<ProctorTabState>(['visible', 'hidden'])
const ACTION_KINDS: ReadonlySet<string> = new Set<ProctorActionKind>([
  'force_submit',
  'extend_time',
])

const isString = (value: unknown): value is string => typeof value === 'string'
const isNumber = (value: unknown): value is number =>
  typeof value === 'number' && Number.isFinite(value)
const optional = (value: unknown, check: (item: unknown) => boolean): boolean =>
  value === undefined || check(value)

function isProctorPresence(value: unknown): value is ProctorPresenceStatus {
  return typeof value === 'string' && PRESENCE_STATUSES.has(value)
}

function isProctorTabState(value: unknown): value is ProctorTabState {
  return typeof value === 'string' && TAB_STATES.has(value)
}

function isProctorActionKind(value: unknown): value is ProctorActionKind {
  return typeof value === 'string' && ACTION_KINDS.has(value)
}

function isParticipant(value: unknown): value is ProctorParticipant {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['username']) &&
    isString(value['full_name']) &&
    optional(value['email'], isString) &&
    optional(value['avatar_url'], isString)
  )
}

export function isProctorSummaryCounts(value: unknown): value is ProctorSummaryCounts {
  return (
    isRecord(value) &&
    isNumber(value['in_progress_count']) &&
    isNumber(value['online_count']) &&
    isNumber(value['offline_count']) &&
    isNumber(value['submitted_count'])
  )
}

export function isProctorAttemptRow(value: unknown): value is ProctorAttemptRow {
  return (
    isRecord(value) &&
    isString(value['attempt_id']) &&
    isString(value['user_id']) &&
    optional(value['user'], isParticipant) &&
    isNumber(value['attempt_number']) &&
    isAttemptStatus(value['status']) &&
    optional(value['submit_reason'], isString) &&
    isProctorPresence(value['presence']) &&
    isProctorTabState(value['tab_state']) &&
    isNumber(value['disconnect_count']) &&
    isNumber(value['tab_hidden_count']) &&
    isNumber(value['answered_count']) &&
    isNumber(value['total_questions']) &&
    isString(value['started_at']) &&
    optional(value['deadline_at'], isString) &&
    optional(value['submitted_at'], isString) &&
    optional(value['last_saved_at'], isString) &&
    optional(value['last_seen_at'], isString)
  )
}

export function isProctorActionRecord(value: unknown): value is ProctorActionRecord {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['quiz_id']) &&
    isString(value['attempt_id']) &&
    isString(value['actor_id']) &&
    optional(value['actor'], isParticipant) &&
    isProctorActionKind(value['action']) &&
    isString(value['reason']) &&
    isNumber(value['delta_seconds']) &&
    isString(value['created_at'])
  )
}

export function isProctorActionResponse(value: unknown): value is ProctorActionResponse {
  return (
    isRecord(value) &&
    isProctorActionRecord(value['action']) &&
    isString(value['attempt_id']) &&
    isAttemptStatus(value['status']) &&
    optional(value['deadline_at'], isString) &&
    optional(value['submitted_at'], isString)
  )
}

export function isQuizProctorSnapshot(value: unknown): value is QuizProctorSnapshot {
  return (
    isRecord(value) &&
    isString(value['quiz_id']) &&
    isString(value['course_id']) &&
    isString(value['quiz_title']) &&
    optional(value['time_limit_seconds'], isNumber) &&
    isString(value['server_time']) &&
    isProctorSummaryCounts(value['summary']) &&
    Array.isArray(value['attempts']) &&
    value['attempts'].every(isProctorAttemptRow) &&
    Array.isArray(value['recent_actions']) &&
    value['recent_actions'].every(isProctorActionRecord)
  )
}
