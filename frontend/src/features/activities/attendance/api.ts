import { apiDownload, apiRequest } from '../../../api/client.ts'
import type { DownloadedFile } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import {
  isAttendanceActivity,
  isAttendanceRecord,
  isAttendanceSession,
  isAttendanceSessionList,
  isAttendanceSessionRecords,
  isAttendanceSummary,
} from './guards.ts'
import type {
  AttendanceActivity,
  AttendanceRecord,
  AttendanceSession,
  AttendanceSessionList,
  AttendanceSessionRecords,
  AttendanceSummary,
  CreateAttendanceRequest,
  CreateAttendanceSessionRequest,
  PutAttendanceRecordsRequest,
  SelfMarkAttendanceRequest,
  UpdateAttendanceRequest,
  UpdateAttendanceSessionRequest,
} from './types.ts'
import { pathWithGroupId } from '../../courses/groups/utils.ts'

const attendancePath = (activityId: string) =>
  `/api/v1/attendance/${encodeURIComponent(activityId)}`
const sessionPath = (sessionId: string) =>
  `/api/v1/attendance/sessions/${encodeURIComponent(sessionId)}`

export function createAttendance(
  courseId: string,
  sectionId: string,
  jsonBody: CreateAttendanceRequest,
): Promise<AttendanceActivity> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/attendance`,
    {
      method: 'POST',
      auth: true,
      jsonBody,
      validate: isAttendanceActivity,
    },
  )
}

export function getAttendance(
  activityId: string,
  signal?: AbortSignal,
): Promise<AttendanceActivity> {
  return apiRequest(attendancePath(activityId), {
    auth: true,
    signal,
    validate: isAttendanceActivity,
  })
}

export function updateAttendance(
  activityId: string,
  jsonBody: UpdateAttendanceRequest,
): Promise<AttendanceActivity> {
  return apiRequest(attendancePath(activityId), {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isAttendanceActivity,
  })
}

export function listAttendanceSessions(
  activityId: string,
  signal?: AbortSignal,
): Promise<AttendanceSessionList> {
  return apiRequest(`${attendancePath(activityId)}/sessions`, {
    auth: true,
    signal,
    validate: isAttendanceSessionList,
  })
}

export function getAttendanceSession(
  sessionId: string,
  signal?: AbortSignal,
): Promise<AttendanceSession> {
  return apiRequest(sessionPath(sessionId), {
    auth: true,
    signal,
    validate: isAttendanceSession,
  })
}

export function createAttendanceSession(
  activityId: string,
  jsonBody: CreateAttendanceSessionRequest,
): Promise<AttendanceSession> {
  return apiRequest(`${attendancePath(activityId)}/sessions`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isAttendanceSession,
  })
}

export function updateAttendanceSession(
  sessionId: string,
  jsonBody: UpdateAttendanceSessionRequest,
): Promise<AttendanceSession> {
  return apiRequest(sessionPath(sessionId), {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isAttendanceSession,
  })
}

export async function deleteAttendanceSession(sessionId: string): Promise<void> {
  await apiRequest<undefined>(sessionPath(sessionId), {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export function listAttendanceSessionRecords(
  sessionId: string,
  signal?: AbortSignal,
  groupId?: string,
): Promise<AttendanceSessionRecords> {
  return apiRequest(pathWithGroupId(`${sessionPath(sessionId)}/records`, groupId), {
    auth: true,
    signal,
    validate: isAttendanceSessionRecords,
  })
}

export function putAttendanceSessionRecords(
  sessionId: string,
  jsonBody: PutAttendanceRecordsRequest,
): Promise<AttendanceSessionRecords> {
  return apiRequest(`${sessionPath(sessionId)}/records`, {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isAttendanceSessionRecords,
  })
}

export function selfMarkAttendance(
  sessionId: string,
  jsonBody?: SelfMarkAttendanceRequest,
): Promise<AttendanceRecord> {
  return apiRequest(`${sessionPath(sessionId)}/self-mark`, {
    method: 'POST',
    auth: true,
    jsonBody: jsonBody ?? {},
    validate: isAttendanceRecord,
  })
}

export function getAttendanceSummary(
  activityId: string,
  signal?: AbortSignal,
  groupId?: string,
): Promise<AttendanceSummary> {
  return apiRequest(pathWithGroupId(`${attendancePath(activityId)}/summary`, groupId), {
    auth: true,
    signal,
    validate: isAttendanceSummary,
  })
}

export function exportAttendanceCsv(activityId: string, groupId?: string): Promise<DownloadedFile> {
  return apiDownload(pathWithGroupId(`${attendancePath(activityId)}/export`, groupId), {
    accept: 'text/csv',
  })
}
