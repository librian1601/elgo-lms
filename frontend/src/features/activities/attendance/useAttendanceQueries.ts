import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import * as api from './api.ts'
import type {
  CreateAttendanceSessionRequest,
  PutAttendanceRecordItem,
  UpdateAttendanceSessionRequest,
} from './types.ts'

export const attendanceKeys = {
  detail: (activityId: string) => ['attendance', 'detail', activityId] as const,
  sessions: (activityId: string) => ['attendance', 'sessions', activityId] as const,
  session: (sessionId: string) => ['attendance', 'session', sessionId] as const,
  records: (sessionId: string) => ['attendance', 'records', sessionId] as const,
  summary: (activityId: string) => ['attendance', 'summary', activityId] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useAttendanceSessionsQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...attendanceKeys.sessions(activityId), viewer],
    queryFn: ({ signal }) => api.listAttendanceSessions(activityId, signal),
    enabled: enabled && viewer !== null && activityId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useAttendanceSessionQuery(sessionId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...attendanceKeys.session(sessionId), viewer],
    queryFn: ({ signal }) => api.getAttendanceSession(sessionId, signal),
    enabled: enabled && viewer !== null && sessionId !== '',
    retry: false,
  })
}

export function useAttendanceSessionRecordsQuery(
  sessionId: string,
  enabled = true,
  groupId?: string,
) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...attendanceKeys.records(sessionId), viewer, groupId ?? null],
    queryFn: ({ signal }) => api.listAttendanceSessionRecords(sessionId, signal, groupId),
    enabled: enabled && viewer !== null && sessionId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useAttendanceSummaryQuery(activityId: string, enabled = true, groupId?: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...attendanceKeys.summary(activityId), viewer, groupId ?? null],
    queryFn: ({ signal }) => api.getAttendanceSummary(activityId, signal, groupId),
    enabled: enabled && viewer !== null && activityId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useAttendanceSessionMutations(activityId: string) {
  const client = useQueryClient()
  const invalidateActivity = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: attendanceKeys.sessions(activityId) }),
      client.invalidateQueries({ queryKey: attendanceKeys.summary(activityId) }),
    ])

  return {
    create: useMutation({
      mutationFn: (body: CreateAttendanceSessionRequest) =>
        api.createAttendanceSession(activityId, body),
      onSuccess: invalidateActivity,
    }),
    update: useMutation({
      mutationFn: ({
        sessionId,
        body,
      }: {
        readonly sessionId: string
        readonly body: UpdateAttendanceSessionRequest
      }) => api.updateAttendanceSession(sessionId, body),
      onSuccess: (updated) =>
        Promise.all([
          invalidateActivity(),
          client.invalidateQueries({ queryKey: attendanceKeys.session(updated.id) }),
          client.invalidateQueries({ queryKey: attendanceKeys.records(updated.id) }),
        ]),
    }),
    remove: useMutation({
      mutationFn: (sessionId: string) => api.deleteAttendanceSession(sessionId),
      onSuccess: invalidateActivity,
    }),
    saveRecords: useMutation({
      mutationFn: ({
        sessionId,
        records,
      }: {
        readonly sessionId: string
        readonly records: readonly PutAttendanceRecordItem[]
      }) => api.putAttendanceSessionRecords(sessionId, { records: [...records] }),
      onSuccess: (updated) =>
        Promise.all([
          invalidateActivity(),
          client.invalidateQueries({ queryKey: attendanceKeys.records(updated.session.id) }),
        ]),
    }),
    selfMark: useMutation({
      mutationFn: ({
        sessionId,
        code,
      }: {
        readonly sessionId: string
        readonly code?: string
      }) =>
        api.selfMarkAttendance(
          sessionId,
          code !== undefined && code.trim() !== '' ? { code: code.trim() } : {},
        ),
      onSuccess: invalidateActivity,
    }),
  }
}
