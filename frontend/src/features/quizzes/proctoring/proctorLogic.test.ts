import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  applyProctorActionResponse,
  applyProctorFrame,
  computeRemainingClock,
  filterProctorAttempts,
  recomputeProctorSummary,
} from './proctorLogic.ts'
import { parseProctorFrame } from './protocol.ts'
import type { ProctorAttemptRow, QuizProctorSnapshot } from './types.ts'

function sampleRow(overrides: Partial<ProctorAttemptRow> = {}): ProctorAttemptRow {
  return {
    attempt_id: 'att-1',
    user_id: 'user-1',
    user: { id: 'user-1', username: 'budi', full_name: 'Budi Santoso' },
    attempt_number: 1,
    status: 'in_progress',
    presence: 'online',
    tab_state: 'visible',
    disconnect_count: 0,
    tab_hidden_count: 0,
    answered_count: 2,
    total_questions: 10,
    started_at: '2026-12-13T10:00:00Z',
    deadline_at: '2026-12-13T11:00:00Z',
    ...overrides,
  }
}

function sampleSnapshot(attempts: ProctorAttemptRow[] = [sampleRow()]): QuizProctorSnapshot {
  return {
    quiz_id: 'quiz-1',
    course_id: 'course-1',
    quiz_title: 'UTS Fisika',
    time_limit_seconds: 3600,
    server_time: '2026-12-13T10:15:00Z',
    summary: recomputeProctorSummary(attempts),
    attempts,
    recent_actions: [],
  }
}

describe('parseProctorFrame', () => {
  it('parses proctor.presence, proctor.progress, proctor.submitted, and proctor.action frames', () => {
    const presence = parseProctorFrame({
      type: 'proctor.presence',
      room: 'proctor:quiz-1',
      server_time: '2026-12-13T10:15:05Z',
      payload: {
        attempt_id: 'att-1',
        user_id: 'user-1',
        presence: 'offline',
        tab_state: 'hidden',
        disconnect_count: 2,
        tab_hidden_count: 3,
        last_seen_at: '2026-12-13T10:15:04Z',
      },
    })
    assert.ok(presence !== null && presence.type === 'proctor.presence')
    assert.equal(presence.presence, 'offline')
    assert.equal(presence.tabState, 'hidden')
    assert.equal(presence.disconnectCount, 2)
    assert.equal(presence.tabHiddenCount, 3)

    const progress = parseProctorFrame({
      type: 'proctor.progress',
      payload: {
        attempt_id: 'att-1',
        user_id: 'user-1',
        answered_count: 7,
        total_questions: 10,
        last_saved_at: '2026-12-13T10:16:00Z',
      },
    })
    assert.ok(progress !== null && progress.type === 'proctor.progress')
    assert.equal(progress.answeredCount, 7)

    const action = parseProctorFrame({
      type: 'proctor.action',
      payload: {
        action_id: 'act-1',
        quiz_id: 'quiz-1',
        attempt_id: 'att-1',
        actor_id: 'teacher-1',
        actor_name: 'Ibu Sari',
        action: 'extend_time',
        reason: 'Gangguan listrik',
        delta_seconds: 600,
        deadline_at: '2026-12-13T11:10:00Z',
        status: 'in_progress',
        created_at: '2026-12-13T10:20:00Z',
      },
    })
    assert.ok(action !== null && action.type === 'proctor.action')
    assert.equal(action.deltaSeconds, 600)
    assert.equal(action.actorName, 'Ibu Sari')
  })

  it('rejects malformed or unknown frames cleanly', () => {
    assert.equal(parseProctorFrame(null), null)
    assert.equal(parseProctorFrame({ type: 'unknown' }), null)
    assert.equal(
      parseProctorFrame({ type: 'proctor.presence', payload: { attempt_id: 'att-1' } }),
      null,
    )
  })
})

describe('applyProctorFrame', () => {
  it('updates presence and recomputes summary counts accurately', () => {
    const initial = sampleSnapshot([sampleRow({ presence: 'online' })])
    const frame = parseProctorFrame({
      type: 'proctor.presence',
      payload: {
        attempt_id: 'att-1',
        user_id: 'user-1',
        presence: 'offline',
        tab_state: 'hidden',
        disconnect_count: 1,
        tab_hidden_count: 2,
        last_seen_at: '2026-12-13T10:20:00Z',
      },
    })
    assert.ok(frame !== null)
    const result = applyProctorFrame(initial, frame)
    assert.equal(result.needsRefresh, false)
    assert.equal(result.snapshot.summary.online_count, 0)
    assert.equal(result.snapshot.summary.offline_count, 1)
    assert.equal(result.snapshot.attempts[0]?.disconnect_count, 1)
    assert.equal(result.snapshot.attempts[0]?.tab_hidden_count, 2)
  })

  it('requests a REST refresh when an unknown attempt appears', () => {
    const initial = sampleSnapshot([sampleRow({ attempt_id: 'att-1' })])
    const frame = parseProctorFrame({
      type: 'proctor.progress',
      payload: {
        attempt_id: 'att-new',
        user_id: 'user-2',
        answered_count: 0,
        total_questions: 10,
      },
    })
    assert.ok(frame !== null)
    const result = applyProctorFrame(initial, frame)
    assert.equal(result.needsRefresh, true)
  })

  it('deduplicates proctor actions between REST response and WS broadcast', () => {
    const initial = sampleSnapshot([sampleRow()])
    const afterRest = applyProctorActionResponse(initial, {
      action: {
        id: 'act-9',
        quiz_id: 'quiz-1',
        attempt_id: 'att-1',
        actor_id: 'teacher-1',
        actor: { id: 'teacher-1', username: 'sari', full_name: 'Ibu Sari' },
        action: 'extend_time',
        reason: 'Kendala jaringan',
        delta_seconds: 900,
        created_at: '2026-12-13T10:25:00Z',
      },
      attempt_id: 'att-1',
      status: 'in_progress',
      deadline_at: '2026-12-13T11:15:00Z',
    })
    assert.equal(afterRest.attempts[0]?.deadline_at, '2026-12-13T11:15:00Z')
    assert.equal(afterRest.recent_actions.length, 1)

    const wsEcho = parseProctorFrame({
      type: 'proctor.action',
      payload: {
        action_id: 'act-9',
        quiz_id: 'quiz-1',
        attempt_id: 'att-1',
        actor_id: 'teacher-1',
        actor_name: 'Ibu Sari',
        action: 'extend_time',
        reason: 'Kendala jaringan',
        delta_seconds: 900,
        deadline_at: '2026-12-13T11:15:00Z',
        status: 'in_progress',
        created_at: '2026-12-13T10:25:00Z',
      },
    })
    assert.ok(wsEcho !== null)
    const afterWs = applyProctorFrame(afterRest, wsEcho)
    assert.equal(afterWs.snapshot.recent_actions.length, 1)
  })
})

describe('filterProctorAttempts and computeRemainingClock', () => {
  it('orders offline active learners first, then tab-hidden, online, and submitted', () => {
    const rows = [
      sampleRow({ attempt_id: 'sub', status: 'graded', presence: 'offline', user: { id: 'u1', username: 'ani', full_name: 'Ani' } }),
      sampleRow({ attempt_id: 'on', status: 'in_progress', presence: 'online', tab_state: 'visible', user: { id: 'u2', username: 'citra', full_name: 'Citra' } }),
      sampleRow({ attempt_id: 'hid', status: 'in_progress', presence: 'online', tab_state: 'hidden', user: { id: 'u3', username: 'dedi', full_name: 'Dedi' } }),
      sampleRow({ attempt_id: 'off', status: 'in_progress', presence: 'offline', user: { id: 'u4', username: 'eka', full_name: 'Eka' } }),
    ]
    const all = filterProctorAttempts(rows, 'all', '')
    assert.deepEqual(
      all.map((r) => r.attempt_id),
      ['off', 'hid', 'on', 'sub'],
    )
    assert.deepEqual(
      filterProctorAttempts(rows, 'offline', '').map((r) => r.attempt_id),
      ['off'],
    )
    assert.deepEqual(
      filterProctorAttempts(rows, 'all', 'citra').map((r) => r.attempt_id),
      ['on'],
    )
  })

  it('computes formatted countdown and urgency bands cleanly', () => {
    const now = Date.parse('2026-12-13T10:00:00Z')
    const normal = computeRemainingClock('2026-12-13T11:05:09Z', now)
    assert.deepEqual(normal, { formatted: '1:05:09', remainingMs: 3_909_000, urgency: 'normal' })

    const warning = computeRemainingClock('2026-12-13T10:04:00Z', now)
    assert.equal(warning?.urgency, 'warning')
    assert.equal(warning?.formatted, '04:00')

    const danger = computeRemainingClock('2026-12-13T10:00:45Z', now)
    assert.equal(danger?.urgency, 'danger')
    assert.equal(danger?.formatted, '00:45')

    const expired = computeRemainingClock('2026-12-13T09:59:59Z', now)
    assert.equal(expired?.urgency, 'expired')
    assert.equal(expired?.formatted, '00:00')
  })
})
