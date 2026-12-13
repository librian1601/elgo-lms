import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import {
  getBackgroundJob,
  getCourseCompletion,
  getCourseCompletionReport,
  listBackgroundJobs,
  recordActivityView,
  setActivityCompletionRule,
  setActivityPrerequisites,
  setManualActivityCompletion,
} from '../api.ts'
import type { ListAdminJobsParams } from '../api.ts'
import type {
  CompletionStatus,
  SetActivityCompletionRuleRequest,
} from '../types.ts'
import { isTerminalJobStatus } from '../utils/completionLogic.ts'

export const completionKeys = {
  all: ['completion'] as const,
  course: (courseId: string, viewerId: string | null) =>
    ['completion', 'course', courseId, viewerId] as const,
  report: (courseId: string) => ['completion', 'report', courseId] as const,
}

export const jobKeys = {
  all: ['jobs'] as const,
  detail: (jobId: string) => ['jobs', 'detail', jobId] as const,
  adminList: (params: ListAdminJobsParams) => ['jobs', 'admin', params] as const,
}

export function useCourseCompletionQuery(courseId: string, enabled: boolean) {
  const viewerId = useAuthStore((state) =>
    state.status === 'authenticated' ? (state.user?.id ?? null) : null,
  )
  return useQuery({
    queryKey: completionKeys.course(courseId, viewerId),
    queryFn: ({ signal }) => getCourseCompletion(courseId, signal),
    enabled: enabled && courseId !== '' && viewerId !== null,
  })
}

export function useCourseCompletionReportQuery(courseId: string, enabled: boolean) {
  return useQuery({
    queryKey: completionKeys.report(courseId),
    queryFn: ({ signal }) => getCourseCompletionReport(courseId, signal),
    enabled: enabled && courseId !== '',
  })
}

export function useCompletionMutations(courseId: string) {
  const queryClient = useQueryClient()

  const invalidateCourse = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ['completion', 'course', courseId] }),
      queryClient.invalidateQueries({ queryKey: completionKeys.report(courseId) }),
    ])
  }

  const setRule = useMutation({
    mutationFn: ({
      activityId,
      request,
    }: {
      readonly activityId: string
      readonly request: SetActivityCompletionRuleRequest
    }) => setActivityCompletionRule(activityId, request),
    onSuccess: invalidateCourse,
  })

  const setPrerequisites = useMutation({
    mutationFn: ({
      activityId,
      prerequisiteActivityIds,
    }: {
      readonly activityId: string
      readonly prerequisiteActivityIds: readonly string[]
    }) =>
      setActivityPrerequisites(activityId, {
        prerequisite_activity_ids: [...prerequisiteActivityIds],
      }),
    onSuccess: invalidateCourse,
  })

  const setManual = useMutation({
    mutationFn: ({
      activityId,
      status,
    }: {
      readonly activityId: string
      readonly status: CompletionStatus
    }) => setManualActivityCompletion(activityId, { status }),
    onSuccess: invalidateCourse,
  })

  const recordView = useMutation({
    mutationFn: (activityId: string) => recordActivityView(activityId),
    onSuccess: invalidateCourse,
  })

  return { setRule, setPrerequisites, setManual, recordView }
}

/** Polls GET /api/v1/jobs/{jobId} every 1.2s until the job reaches a terminal state. */
export function useBackgroundJobQuery(jobId: string | null) {
  return useQuery({
    queryKey: jobKeys.detail(jobId ?? ''),
    queryFn: ({ signal }) => getBackgroundJob(jobId ?? '', signal),
    enabled: jobId !== null && jobId !== '',
    refetchInterval: (query) => {
      if (query.state.error !== null) {
        return false
      }
      return isTerminalJobStatus(query.state.data?.status) ? false : 1200
    },
  })
}

export function useAdminJobsQuery(params: ListAdminJobsParams = {}, enabled = true) {
  return useQuery({
    queryKey: jobKeys.adminList(params),
    queryFn: ({ signal }) => listBackgroundJobs(params, signal),
    enabled,
  })
}
