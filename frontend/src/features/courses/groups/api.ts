import { apiRequest } from '../../../api/client.ts'
import type { ApiRequestOptions } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import { listEnrollments } from '../api.ts'
import type { Enrollment } from '../types.ts'
import {
  isAutoAssignResult,
  isCourseGroup,
  isCourseGroupList,
  isCourseGroupMemberList,
} from './guards.ts'
import type {
  AutoAssignCourseGroupsRequest,
  AutoAssignCourseGroupsResult,
  CourseGroup,
  CourseGroupList,
  CourseGroupMemberList,
  CreateCourseGroupRequest,
  UpdateCourseGroupRequest,
} from './types.ts'

const groupsPath = (courseId: string): string =>
  `/api/v1/courses/${encodeURIComponent(courseId)}/groups`
const groupPath = (courseId: string, groupId: string): string =>
  `${groupsPath(courseId)}/${encodeURIComponent(groupId)}`

function send<T>(
  method: 'POST' | 'PATCH',
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  jsonBody: unknown,
): Promise<T> {
  return apiRequest<T>(path, { method, auth: true, jsonBody, validate })
}

async function remove(path: string): Promise<void> {
  await apiRequest<undefined>(path, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export function listCourseGroups(courseId: string, signal?: AbortSignal): Promise<CourseGroupList> {
  return apiRequest(groupsPath(courseId), { auth: true, signal, validate: isCourseGroupList })
}

export function createCourseGroup(
  courseId: string,
  body: CreateCourseGroupRequest,
): Promise<CourseGroup> {
  return send('POST', groupsPath(courseId), isCourseGroup, body)
}

export function updateCourseGroup(
  courseId: string,
  groupId: string,
  body: UpdateCourseGroupRequest,
): Promise<CourseGroup> {
  return send('PATCH', groupPath(courseId, groupId), isCourseGroup, body)
}

export function deleteCourseGroup(courseId: string, groupId: string): Promise<void> {
  return remove(groupPath(courseId, groupId))
}

export function listCourseGroupMembers(
  courseId: string,
  groupId: string,
  signal?: AbortSignal,
): Promise<CourseGroupMemberList> {
  return apiRequest(`${groupPath(courseId, groupId)}/members`, {
    auth: true,
    signal,
    validate: isCourseGroupMemberList,
  })
}

export function addCourseGroupMembers(
  courseId: string,
  groupId: string,
  userIds: readonly string[],
): Promise<CourseGroup> {
  return send('POST', `${groupPath(courseId, groupId)}/members`, isCourseGroup, {
    user_ids: userIds,
  })
}

export function removeCourseGroupMember(
  courseId: string,
  groupId: string,
  userId: string,
): Promise<void> {
  return remove(`${groupPath(courseId, groupId)}/members/${encodeURIComponent(userId)}`)
}

export function autoAssignCourseGroups(
  courseId: string,
  body: AutoAssignCourseGroupsRequest,
): Promise<AutoAssignCourseGroupsResult> {
  return send('POST', `${groupsPath(courseId)}/auto-assign`, isAutoAssignResult, body)
}

/** Every active participant of the course, read a full page at a time. */
export async function listActiveParticipants(
  courseId: string,
  signal?: AbortSignal,
): Promise<Enrollment[]> {
  const limit = 100
  const found: Enrollment[] = []
  for (let offset = 0; ; offset += limit) {
    const page = await listEnrollments(courseId, { limit, offset }, signal)
    found.push(...page.items.filter((item) => item.status === 'active'))
    if (offset + limit >= page.total) {
      return found
    }
  }
}
