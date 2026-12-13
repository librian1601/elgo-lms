import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type AttendanceStatus = Schemas['AttendanceStatus']
export type AttendanceActivity = Schemas['AttendanceActivity']
export type CreateAttendanceRequest = Schemas['CreateAttendanceRequest']
export type UpdateAttendanceRequest = Schemas['UpdateAttendanceRequest']
export type AttendanceRecord = Schemas['AttendanceRecord']
export type AttendanceSessionCounts = Schemas['AttendanceSessionCounts']
export type AttendanceSession = Schemas['AttendanceSession']
export type AttendanceSessionList = Schemas['AttendanceSessionList']
export type CreateAttendanceSessionRequest = Schemas['CreateAttendanceSessionRequest']
export type UpdateAttendanceSessionRequest = Schemas['UpdateAttendanceSessionRequest']
export type AttendanceRosterEntry = Schemas['AttendanceRosterEntry']
export type AttendanceSessionRecords = Schemas['AttendanceSessionRecords']
export type PutAttendanceRecordItem = Schemas['PutAttendanceRecordItem']
export type PutAttendanceRecordsRequest = Schemas['PutAttendanceRecordsRequest']
export type SelfMarkAttendanceRequest = Schemas['SelfMarkAttendanceRequest']
export type AttendanceStudentSummary = Schemas['AttendanceStudentSummary']
export type AttendanceSummary = Schemas['AttendanceSummary']

export const ATTENDANCE_STATUSES: readonly AttendanceStatus[] = [
  'present',
  'late',
  'excused',
  'absent',
]

export interface SessionFormDraft {
  readonly title: string
  readonly description: string
  readonly startsAt: string
  readonly endsAt: string
  readonly allowSelfMark: boolean
  readonly selfMarkCode: string
}

export interface RollCallDraftRow {
  readonly status: AttendanceStatus | null
  readonly remarks: string
}
