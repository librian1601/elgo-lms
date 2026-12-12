import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError } from '../../../api/types.ts'
import * as api from '../api.ts'
import type { ListSubmissionsParams } from '../api.ts'
import type { GradeSubmissionRequest, NewSubmission } from '../types.ts'
import { activityKeys, DOWNLOAD_REFRESH_MS, useViewerId } from './useActivityQueries.ts'

const submissionKeys = {
  mine: (assignmentId: string) => ['assignments', 'mine', assignmentId] as const,
  list: (assignmentId: string) => ['assignments', 'submissions', assignmentId] as const,
}

export function useMySubmissionQuery(assignmentId: string, enabled: boolean) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...submissionKeys.mine(assignmentId), viewer],
    queryFn: ({ signal }) => api.getMySubmission(assignmentId, signal),
    enabled: enabled && viewer !== null,
    refetchInterval: (query) =>
      query.state.data?.download_url === undefined ? false : DOWNLOAD_REFRESH_MS,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useSubmitMutation(assignmentId: string) {
  const client = useQueryClient()
  const viewer = useViewerId()
  // Also after a refusal: the deadline passed or a grade arrived meanwhile.
  const refresh = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: activityKeys.assignment(assignmentId) }),
      client.invalidateQueries({ queryKey: submissionKeys.mine(assignmentId) }),
      client.invalidateQueries({ queryKey: submissionKeys.list(assignmentId) }),
    ])
  return useMutation({
    mutationFn: (input: NewSubmission) => api.submitAssignment(assignmentId, input),
    onSuccess: (saved) => {
      client.setQueryData([...submissionKeys.mine(assignmentId), viewer], saved)
      return refresh()
    },
    onError: refresh,
  })
}

export function useSubmissionsQuery(assignmentId: string, params: ListSubmissionsParams) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...submissionKeys.list(assignmentId), viewer, params],
    queryFn: ({ signal }) => api.listSubmissions(assignmentId, params, signal),
    enabled: viewer !== null,
    placeholderData: keepPreviousData,
    refetchInterval: DOWNLOAD_REFRESH_MS,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

/**
 * One submission, for the grading page. Kept under the list key, so a grade
 * refreshes it too; refetched like the list, so its download URL stays valid.
 */
export function useSubmissionQuery(assignmentId: string, submissionId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...submissionKeys.list(assignmentId), viewer, 'one', submissionId],
    queryFn: async () => {
      const found = await api.findSubmission(assignmentId, submissionId)
      if (found === null) {
        throw new ApiError(404, 'not_found', 'Submission not found')
      }
      return found
    },
    enabled: viewer !== null,
    refetchInterval: DOWNLOAD_REFRESH_MS,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useGradeMutation(assignmentId: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({ submissionId, body }: { submissionId: string; body: GradeSubmissionRequest }) =>
      api.gradeSubmission(assignmentId, submissionId, body),
    // Also after a refusal: the listed submission has changed since it was read.
    onSettled: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: submissionKeys.list(assignmentId) }),
        client.invalidateQueries({ queryKey: submissionKeys.mine(assignmentId) }),
        client.invalidateQueries({ queryKey: activityKeys.assignment(assignmentId) }),
      ]),
  })
}
