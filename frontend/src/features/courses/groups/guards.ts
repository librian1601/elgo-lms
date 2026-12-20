import type {
  AutoAssignCourseGroupsResult,
  AutoAssignedCourseGroup,
  CourseGroup,
  CourseGroupList,
  CourseGroupMember,
  CourseGroupMemberList,
  Participant,
} from './types.ts'

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isOptionalString(value: unknown): boolean {
  return value === undefined || typeof value === 'string'
}

const GROUP_MODES: ReadonlySet<unknown> = new Set(['none', 'separate', 'visible'])

export function isParticipant(value: unknown): value is Participant {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['username'] === 'string' &&
    typeof value['full_name'] === 'string' &&
    isOptionalString(value['email']) &&
    isOptionalString(value['avatar_url'])
  )
}

export function isCourseGroup(value: unknown): value is CourseGroup {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['course_id'] === 'string' &&
    typeof value['name'] === 'string' &&
    isOptionalString(value['id_number']) &&
    typeof value['description'] === 'string' &&
    typeof value['member_count'] === 'number' &&
    typeof value['is_member'] === 'boolean'
  )
}

export function isCourseGroupList(value: unknown): value is CourseGroupList {
  return (
    isRecord(value) &&
    GROUP_MODES.has(value['group_mode']) &&
    typeof value['can_manage'] === 'boolean' &&
    Array.isArray(value['items']) &&
    value['items'].every(isCourseGroup)
  )
}

export function isCourseGroupMember(value: unknown): value is CourseGroupMember {
  if (!isRecord(value)) {
    return false
  }
  const user = value['user']
  return (
    typeof value['user_id'] === 'string' &&
    typeof value['added_at'] === 'string' &&
    isOptionalString(value['role_slug']) &&
    (user === undefined || isParticipant(user))
  )
}

export function isCourseGroupMemberList(value: unknown): value is CourseGroupMemberList {
  return isRecord(value) && Array.isArray(value['items']) && value['items'].every(isCourseGroupMember)
}

function isAutoAssignedGroup(value: unknown): value is AutoAssignedCourseGroup {
  return (
    isRecord(value) &&
    isOptionalString(value['id']) &&
    typeof value['name'] === 'string' &&
    Array.isArray(value['members']) &&
    value['members'].every(isParticipant)
  )
}

export function isAutoAssignResult(value: unknown): value is AutoAssignCourseGroupsResult {
  return (
    isRecord(value) &&
    typeof value['dry_run'] === 'boolean' &&
    typeof value['assigned_count'] === 'number' &&
    Array.isArray(value['groups']) &&
    value['groups'].every(isAutoAssignedGroup)
  )
}
