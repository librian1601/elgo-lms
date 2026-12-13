import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  buildInitialRollCallDraft,
  isAttendanceSessionList,
  isAttendanceSummary,
  isRollCallDirty,
  markAllPresent,
  toPutAttendanceRecords,
  validateSessionFormDraft,
} from './guards.ts'
import type { AttendanceRosterEntry, AttendanceSessionList, AttendanceSummary } from './types.ts'

const SAMPLE_SESSIONS: AttendanceSessionList = {
  items: [
    {
      id: 'sess-1',
      activity_id: 'act-1',
      title: 'Pertemuan 1',
      description: 'Ruang 301',
      starts_at: '2026-12-13T08:00:00Z',
      ends_at: '2026-12-13T09:30:00Z',
      allow_self_mark: true,
      requires_code: true,
      self_mark_code: null,
      is_open_for_self_mark: true,
      created_at: '2026-12-13T07:00:00Z',
      updated_at: '2026-12-13T07:00:00Z',
    },
  ],
  can_manage: false,
}

const SAMPLE_SUMMARY: AttendanceSummary = {
  activity_id: 'act-1',
  total_sessions: 2,
  can_manage: true,
  students: [
    {
      user_id: 'u-1',
      full_name: 'Ana Pratama',
      username: 'ana',
      present_count: 2,
      late_count: 0,
      excused_count: 0,
      absent_count: 0,
      unmarked_count: 0,
      attendance_rate: 100,
    },
  ],
}

const SAMPLE_ROSTER: readonly AttendanceRosterEntry[] = [
  {
    user_id: 'u-1',
    full_name: 'Ana Pratama',
    username: 'ana',
    status: 'late',
    remarks: 'Macet',
    self_marked: false,
  },
  {
    user_id: 'u-2',
    full_name: 'Budi Santoso',
    username: 'budi',
    remarks: '',
    self_marked: false,
  },
]

describe('attendance runtime guards & pure helpers', () => {
  it('validates session lists and summaries', () => {
    assert.equal(isAttendanceSessionList(SAMPLE_SESSIONS), true)
    assert.equal(isAttendanceSessionList({ items: [{}] }), false)
    assert.equal(isAttendanceSummary(SAMPLE_SUMMARY), true)
    assert.equal(isAttendanceSummary({ activity_id: 'x', students: [] }), false)
  })

  it('validates session form draft times and PIN code', () => {
    const badRange = validateSessionFormDraft({
      title: 'Sesi 1',
      description: '',
      startsAt: '2026-12-13T10:00',
      endsAt: '2026-12-13T09:00',
      allowSelfMark: false,
      selfMarkCode: '',
    })
    assert.equal(badRange.ok, false)
    if (!badRange.ok) {
      assert.equal(badRange.problem.kind, 'ends_before_starts')
    }

    const badPin = validateSessionFormDraft({
      title: 'Sesi 1',
      description: '',
      startsAt: '2026-12-13T08:00',
      endsAt: '2026-12-13T09:00',
      allowSelfMark: true,
      selfMarkCode: '12 34',
    })
    assert.equal(badPin.ok, false)
    if (!badPin.ok) {
      assert.equal(badPin.problem.kind, 'code_whitespace')
    }

    const ok = validateSessionFormDraft({
      title: '  Sesi 1  ',
      description: 'Lab A',
      startsAt: '2026-12-13T08:00',
      endsAt: '2026-12-13T09:00',
      allowSelfMark: true,
      selfMarkCode: ' 8492 ',
    })
    assert.equal(ok.ok, true)
    if (ok.ok) {
      assert.equal(ok.payload.title, 'Sesi 1')
      assert.equal(ok.payload.self_mark_code, '8492')
    }
  })

  it('supports mark-all-present and dirty checking for bulk roll-call', () => {
    const initial = buildInitialRollCallDraft(SAMPLE_ROSTER)
    assert.equal(isRollCallDirty(SAMPLE_ROSTER, initial, initial), false)

    const markedAll = markAllPresent(SAMPLE_ROSTER, initial)
    assert.equal(isRollCallDirty(SAMPLE_ROSTER, markedAll, initial), true)
    assert.equal(markedAll['u-1']?.status, 'present')
    assert.equal(markedAll['u-1']?.remarks, 'Macet')
    assert.equal(markedAll['u-2']?.status, 'present')

    const payload = toPutAttendanceRecords(SAMPLE_ROSTER, markedAll)
    assert.deepEqual(payload, [
      { user_id: 'u-1', status: 'present', remarks: 'Macet' },
      { user_id: 'u-2', status: 'present', remarks: '' },
    ])
  })
})
