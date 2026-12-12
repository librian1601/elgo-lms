import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import { courseKeys } from '../../courses/hooks/useCourseQueries.ts'
import * as api from '../api.ts'
import type { ListCohortMembersParams, ListCohortsParams } from '../api.ts'
import type {
  CreateCohortRequest,
  CreateCourseCohortSyncRequest,
  UpdateCohortRequest,
} from '../types.ts'

export const COHORTS_PAGE_SIZE = 20
export const COHORT_MEMBERS_PAGE_SIZE = 20
export const CANDIDATE_MIN_QUERY_LEN = 2
export const CANDIDATE_MAX_RESULTS = 20

export const cohortKeys = {
  all: ['cohorts'] as const,
  lists: () => [...cohortKeys.all, 'list'] as const,
  list: (viewer: string | null, params: ListCohortsParams) =>
    [...cohortKeys.lists(), viewer, params] as const,
  detail: (cohortId: string) => [...cohortKeys.all, 'detail', cohortId] as const,
  members: (cohortId: string) => [...cohortKeys.all, 'members', cohortId] as const,
  membersPage: (cohortId: string, viewer: string | null, params: ListCohortMembersParams) =>
    [...cohortKeys.members(cohortId), viewer, params] as const,
  candidates: (cohortId: string, viewer: string | null, q: string) =>
    [...cohortKeys.all, 'candidates', cohortId, viewer, q] as const,
  courseSyncs: (courseId: string) => [...cohortKeys.all, 'course-syncs', courseId] as const,
  eligibleForCourse: (courseId: string, viewer: string | null, q: string) =>
    [...cohortKeys.all, 'eligible', courseId, viewer, q] as const,
}

export function useCohortsQuery(params: ListCohortsParams) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  return useQuery({
    queryKey: cohortKeys.list(viewer, params),
    queryFn: ({ signal }) => api.listCohorts(params, signal),
    enabled: viewer !== null,
    placeholderData: keepPreviousData,
  })
}

export function useCohortQuery(cohortId: string) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  return useQuery({
    queryKey: [...cohortKeys.detail(cohortId), viewer],
    queryFn: ({ signal }) => api.getCohort(cohortId, signal),
    enabled: viewer !== null && cohortId !== '',
    retry: false,
  })
}

export function useCohortMutations() {
  const queryClient = useQueryClient()
  const invalidateAll = async () => {
    await queryClient.invalidateQueries({ queryKey: cohortKeys.all })
    await queryClient.invalidateQueries({ queryKey: courseKeys.courses })
  }

  return {
    create: useMutation({
      mutationFn: (body: CreateCohortRequest) => api.createCohort(body),
      onSuccess: () => queryClient.invalidateQueries({ queryKey: cohortKeys.lists() }),
    }),
    update: useMutation({
      mutationFn: ({ id, body }: { readonly id: string; readonly body: UpdateCohortRequest }) =>
        api.updateCohort(id, body),
      onSuccess: async () => {
        await queryClient.invalidateQueries({ queryKey: cohortKeys.all })
      },
    }),
    remove: useMutation({
      mutationFn: (id: string) => api.deleteCohort(id),
      onSuccess: invalidateAll,
    }),
  }
}

export function useCohortMembersQuery(cohortId: string, params: ListCohortMembersParams) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  return useQuery({
    queryKey: cohortKeys.membersPage(cohortId, viewer, params),
    queryFn: ({ signal }) => api.listCohortMembers(cohortId, params, signal),
    enabled: viewer !== null && cohortId !== '',
    placeholderData: keepPreviousData,
    retry: false,
  })
}

export function useCohortCandidatesQuery(cohortId: string, query: string, enabled = true) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  const trimmed = query.trim()
  return useQuery({
    queryKey: cohortKeys.candidates(cohortId, viewer, trimmed),
    queryFn: ({ signal }) =>
      api.searchCohortCandidates(
        cohortId,
        { q: trimmed, limit: CANDIDATE_MAX_RESULTS, offset: 0 },
        signal,
      ),
    enabled: enabled && viewer !== null && cohortId !== '' && trimmed.length >= CANDIDATE_MIN_QUERY_LEN,
    retry: false,
  })
}

export function useCohortMemberMutations(cohortId: string) {
  const queryClient = useQueryClient()
  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: cohortKeys.all })
    await queryClient.invalidateQueries({ queryKey: courseKeys.courses })
  }

  return {
    addMany: useMutation({
      mutationFn: (userIds: readonly string[]) =>
        api.addCohortMembers(cohortId, { user_ids: [...userIds] }),
      onSuccess: refresh,
    }),
    removeMany: useMutation({
      mutationFn: (userIds: readonly string[]) =>
        api.removeCohortMembers(cohortId, { user_ids: [...userIds] }),
      onSuccess: refresh,
    }),
    removeOne: useMutation({
      mutationFn: (userId: string) => api.removeCohortMember(cohortId, userId),
      onSuccess: refresh,
    }),
  }
}

export function useCourseCohortSyncsQuery(courseId: string) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  return useQuery({
    queryKey: [...cohortKeys.courseSyncs(courseId), viewer],
    queryFn: ({ signal }) => api.listCourseCohortSyncs(courseId, signal),
    enabled: viewer !== null && courseId !== '',
    retry: false,
  })
}

export function useEligibleCourseCohortsQuery(courseId: string, q: string, enabled: boolean) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  const trimmed = q.trim()
  return useQuery({
    queryKey: cohortKeys.eligibleForCourse(courseId, viewer, trimmed),
    queryFn: ({ signal }) =>
      api.listCohorts(
        { courseId, q: trimmed, limit: 100, offset: 0 },
        signal,
      ),
    enabled: enabled && viewer !== null && courseId !== '',
    retry: false,
  })
}

export function useCourseCohortSyncMutations(courseId: string) {
  const queryClient = useQueryClient()
  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: cohortKeys.courseSyncs(courseId) })
    await queryClient.invalidateQueries({ queryKey: courseKeys.enrollments(courseId) })
    await queryClient.invalidateQueries({ queryKey: courseKeys.courses })
  }

  return {
    create: useMutation({
      mutationFn: (body: CreateCourseCohortSyncRequest) =>
        api.createCourseCohortSync(courseId, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (syncId: string) => api.deleteCourseCohortSync(courseId, syncId),
      onSuccess: refresh,
    }),
  }
}
