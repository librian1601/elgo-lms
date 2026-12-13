import type {
  AttendanceActivity,
  AttendanceRecord,
  AttendanceRosterEntry,
  AttendanceSession,
  AttendanceSessionCounts,
  AttendanceSessionList,
  AttendanceSessionRecords,
  AttendanceStatus,
  AttendanceStudentSummary,
  AttendanceSummary,
  PutAttendanceRecordItem,
  RollCallDraftRow,
  SessionFormDraft,
} from './types.ts'

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function isAttendanceStatus(value: unknown): value is AttendanceStatus {
  return value === 'present' || value === 'late' || value === 'excused' || value === 'absent'
}

export function isAttendanceActivity(value: unknown): value is AttendanceActivity {
  return (
    isRecord(value) &&
    isRecord(value['activity']) &&
    typeof value['activity']['id'] === 'string' &&
    typeof value['can_manage'] === 'boolean'
  )
}

export function isAttendanceRecord(value: unknown): value is AttendanceRecord {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['session_id'] === 'string' &&
    typeof value['user_id'] === 'string' &&
    isAttendanceStatus(value['status']) &&
    typeof value['remarks'] === 'string' &&
    typeof value['marked_by'] === 'string' &&
    typeof value['marked_at'] === 'string' &&
    typeof value['self_marked'] === 'boolean'
  )
}

function isAttendanceSessionCounts(value: unknown): value is AttendanceSessionCounts {
  return (
    isRecord(value) &&
    typeof value['present'] === 'number' &&
    typeof value['late'] === 'number' &&
    typeof value['excused'] === 'number' &&
    typeof value['absent'] === 'number' &&
    typeof value['total_marked'] === 'number'
  )
}

export function isAttendanceSession(value: unknown): value is AttendanceSession {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['activity_id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['description'] === 'string' &&
    typeof value['starts_at'] === 'string' &&
    typeof value['ends_at'] === 'string' &&
    typeof value['allow_self_mark'] === 'boolean' &&
    typeof value['requires_code'] === 'boolean' &&
    typeof value['is_open_for_self_mark'] === 'boolean' &&
    (value['my_record'] === undefined || isAttendanceRecord(value['my_record'])) &&
    (value['counts'] === undefined || isAttendanceSessionCounts(value['counts']))
  )
}

export function isAttendanceSessionList(value: unknown): value is AttendanceSessionList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isAttendanceSession) &&
    typeof value['can_manage'] === 'boolean'
  )
}

export function isAttendanceRosterEntry(value: unknown): value is AttendanceRosterEntry {
  return (
    isRecord(value) &&
    typeof value['user_id'] === 'string' &&
    typeof value['full_name'] === 'string' &&
    typeof value['username'] === 'string' &&
    typeof value['remarks'] === 'string' &&
    typeof value['self_marked'] === 'boolean' &&
    (value['status'] === undefined || isAttendanceStatus(value['status']))
  )
}

export function isAttendanceSessionRecords(value: unknown): value is AttendanceSessionRecords {
  return (
    isRecord(value) &&
    isAttendanceSession(value['session']) &&
    Array.isArray(value['items']) &&
    value['items'].every(isAttendanceRosterEntry)
  )
}

export function isAttendanceStudentSummary(value: unknown): value is AttendanceStudentSummary {
  return (
    isRecord(value) &&
    typeof value['user_id'] === 'string' &&
    typeof value['full_name'] === 'string' &&
    typeof value['username'] === 'string' &&
    typeof value['present_count'] === 'number' &&
    typeof value['late_count'] === 'number' &&
    typeof value['excused_count'] === 'number' &&
    typeof value['absent_count'] === 'number' &&
    typeof value['unmarked_count'] === 'number' &&
    typeof value['attendance_rate'] === 'number'
  )
}

export function isAttendanceSummary(value: unknown): value is AttendanceSummary {
  return (
    isRecord(value) &&
    typeof value['activity_id'] === 'string' &&
    typeof value['total_sessions'] === 'number' &&
    typeof value['can_manage'] === 'boolean' &&
    Array.isArray(value['students']) &&
    value['students'].every(isAttendanceStudentSummary)
  )
}

export type SessionDraftProblem =
  | { readonly field: 'starts_at'; readonly kind: 'starts_required' }
  | { readonly field: 'ends_at'; readonly kind: 'ends_required' }
  | { readonly field: 'ends_at'; readonly kind: 'ends_before_starts' }
  | { readonly field: 'self_mark_code'; readonly kind: 'code_whitespace' }

export interface ValidatedSessionPayload {
  readonly title: string
  readonly description: string
  readonly starts_at: string
  readonly ends_at: string
  readonly allow_self_mark: boolean
  readonly self_mark_code: string | null
}

/** Validates session form inputs and normalizes ISO-8601 UTC timestamps. */
export function validateSessionFormDraft(
  draft: SessionFormDraft,
):
  | { readonly ok: true; readonly payload: ValidatedSessionPayload }
  | { readonly ok: false; readonly problem: SessionDraftProblem } {
  if (draft.startsAt.trim() === '') {
    return { ok: false, problem: { field: 'starts_at', kind: 'starts_required' } }
  }
  if (draft.endsAt.trim() === '') {
    return { ok: false, problem: { field: 'ends_at', kind: 'ends_required' } }
  }
  const startDate = new Date(draft.startsAt)
  const endDate = new Date(draft.endsAt)
  if (Number.isNaN(startDate.getTime())) {
    return { ok: false, problem: { field: 'starts_at', kind: 'starts_required' } }
  }
  if (Number.isNaN(endDate.getTime()) || endDate.getTime() <= startDate.getTime()) {
    return { ok: false, problem: { field: 'ends_at', kind: 'ends_before_starts' } }
  }
  const rawCode = draft.selfMarkCode.trim()
  if (draft.allowSelfMark && rawCode !== '' && /\s/.test(rawCode)) {
    return { ok: false, problem: { field: 'self_mark_code', kind: 'code_whitespace' } }
  }
  return {
    ok: true,
    payload: {
      title: draft.title.trim(),
      description: draft.description.trim(),
      starts_at: startDate.toISOString(),
      ends_at: endDate.toISOString(),
      allow_self_mark: draft.allowSelfMark,
      self_mark_code: draft.allowSelfMark && rawCode !== '' ? rawCode : null,
    },
  }
}

/** Builds the initial roll-call map from server roster entries. */
export function buildInitialRollCallDraft(
  entries: readonly AttendanceRosterEntry[],
): Readonly<Record<string, RollCallDraftRow>> {
  const map: Record<string, RollCallDraftRow> = {}
  for (const entry of entries) {
    map[entry.user_id] = {
      status: entry.status ?? null,
      remarks: entry.remarks,
    }
  }
  return map
}

/** Applies "Mark all present" immutably while preserving existing remarks. */
export function markAllPresent(
  entries: readonly AttendanceRosterEntry[],
  current: Readonly<Record<string, RollCallDraftRow>>,
): Readonly<Record<string, RollCallDraftRow>> {
  const next: Record<string, RollCallDraftRow> = {}
  for (const entry of entries) {
    const existing = current[entry.user_id]
    next[entry.user_id] = {
      status: 'present',
      remarks: existing?.remarks ?? entry.remarks,
    }
  }
  return next
}

/** Collects every student row that has a selected status into PUT records payload. */
export function toPutAttendanceRecords(
  entries: readonly AttendanceRosterEntry[],
  draft: Readonly<Record<string, RollCallDraftRow>>,
): readonly PutAttendanceRecordItem[] {
  const records: PutAttendanceRecordItem[] = []
  for (const entry of entries) {
    const row = draft[entry.user_id]
    if (row === undefined || row.status === null) {
      continue
    }
    records.push({
      user_id: entry.user_id,
      status: row.status,
      remarks: row.remarks.trim(),
    })
  }
  return records
}

/** Reports whether the teacher edited any status or remark relative to initial state. */
export function isRollCallDirty(
  entries: readonly AttendanceRosterEntry[],
  current: Readonly<Record<string, RollCallDraftRow>>,
  initial: Readonly<Record<string, RollCallDraftRow>>,
): boolean {
  for (const entry of entries) {
    const a = current[entry.user_id]
    const b = initial[entry.user_id]
    if (a?.status !== b?.status || (a?.remarks ?? '') !== (b?.remarks ?? '')) {
      return true
    }
  }
  return false
}
