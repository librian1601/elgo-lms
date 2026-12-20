import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'react-router'
import { useAuthStore } from '../../../core/auth/index.ts'
import { courseKeys } from '../hooks/useCourseQueries.ts'
import { useUpdateParams } from '../hooks/useUrlState.ts'
import * as api from './api.ts'
import type {
  AutoAssignCourseGroupsRequest,
  CourseGroup,
  CreateCourseGroupRequest,
  UpdateCourseGroupRequest,
} from './types.ts'
import { resolveGroupFilter } from './utils.ts'

/** Under the course keys, so that enrolment changes, which leave groups, refresh them too. */
export const groupKeys = {
  all: (courseId: string) => [...courseKeys.courses, 'groups', courseId] as const,
  members: (courseId: string, groupId: string) =>
    [...groupKeys.all(courseId), 'members', groupId] as const,
  participants: (courseId: string) => [...groupKeys.all(courseId), 'participants'] as const,
}

/** The groups the current user may see in the course, with its group mode. */
export function useCourseGroupsQuery(courseId: string, enabled = true) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  return useQuery({
    queryKey: [...groupKeys.all(courseId), viewer, 'list'],
    queryFn: ({ signal }) => api.listCourseGroups(courseId, signal),
    enabled: enabled && viewer !== null && courseId !== '',
    retry: false,
  })
}

export function useCourseGroupMembersQuery(courseId: string, groupId: string) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  return useQuery({
    queryKey: [...groupKeys.members(courseId, groupId), viewer],
    queryFn: ({ signal }) => api.listCourseGroupMembers(courseId, groupId, signal),
    enabled: viewer !== null && courseId !== '' && groupId !== '',
    retry: false,
  })
}

/** Candidates for a group: the active participants, which only managers may list. */
export function useActiveParticipantsQuery(courseId: string, enabled: boolean) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  return useQuery({
    queryKey: [...groupKeys.participants(courseId), viewer],
    queryFn: ({ signal }) => api.listActiveParticipants(courseId, signal),
    enabled: enabled && viewer !== null && courseId !== '',
    retry: false,
  })
}

export function useCourseGroupMutations(courseId: string) {
  const client = useQueryClient()
  // Group filters of the participant list follow membership as well.
  const refresh = async () => {
    await Promise.all([
      client.invalidateQueries({ queryKey: groupKeys.all(courseId) }),
      client.invalidateQueries({ queryKey: courseKeys.enrollments(courseId) }),
    ])
  }
  return {
    create: useMutation({
      mutationFn: (body: CreateCourseGroupRequest) => api.createCourseGroup(courseId, body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({ groupId, body }: { groupId: string; body: UpdateCourseGroupRequest }) =>
        api.updateCourseGroup(courseId, groupId, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (groupId: string) => api.deleteCourseGroup(courseId, groupId),
      onSuccess: refresh,
    }),
    addMembers: useMutation({
      mutationFn: ({ groupId, userIds }: { groupId: string; userIds: readonly string[] }) =>
        api.addCourseGroupMembers(courseId, groupId, userIds),
      onSuccess: refresh,
    }),
    removeMember: useMutation({
      mutationFn: ({ groupId, userId }: { groupId: string; userId: string }) =>
        api.removeCourseGroupMember(courseId, groupId, userId),
      onSuccess: refresh,
    }),
    autoAssign: useMutation({
      mutationFn: (body: AutoAssignCourseGroupsRequest) => api.autoAssignCourseGroups(courseId, body),
      onSuccess: async (result) => {
        if (!result.dry_run) {
          await refresh()
        }
      },
    }),
  }
}

export const GROUP_FILTER_PARAM = 'group'

export interface CourseGroupFilterState {
  /** The groups the filter offers; empty hides it. */
  readonly groups: readonly CourseGroup[]
  /** The chosen group, to send as `group_id`; undefined means every participant. */
  readonly groupId: string | undefined
  readonly setGroupId: (groupId: string) => void
}

/**
 * The `?group=` filter of a course screen. The id is checked against the
 * groups once they are known, so a deleted group falls back to everyone.
 */
export function useCourseGroupFilter(courseId: string, enabled = true): CourseGroupFilterState {
  const [params] = useSearchParams()
  const update = useUpdateParams()
  const query = useCourseGroupsQuery(courseId, enabled)
  const groups = query.data?.items ?? []
  const raw = params.get(GROUP_FILTER_PARAM) ?? ''
  // Unknown while loading: the id in the address is trusted until the list arrives.
  const groupId = resolveGroupFilter(raw, query.isError ? [] : query.data?.items)
  return {
    groups,
    groupId,
    setGroupId: (next) => update({ [GROUP_FILTER_PARAM]: next, page: null }),
  }
}
