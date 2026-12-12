import type {
  AddCohortMembersResponse,
  Cohort,
  CohortList,
  CohortMember,
  CohortMemberList,
  CohortScope,
  CourseCohortSync,
  CourseCohortSyncList,
  CourseRole,
  RemoveCohortMembersResponse,
  UserCandidate,
  UserCandidateList,
} from './types.ts'

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isOptionalString(value: unknown): value is string | undefined {
  return value === undefined || typeof value === 'string'
}

function isStringArray(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item): item is string => typeof item === 'string')
}

function isPage(value: Record<string, unknown>): boolean {
  return (
    typeof value['total'] === 'number' &&
    typeof value['limit'] === 'number' &&
    typeof value['offset'] === 'number'
  )
}

export function isCohortScope(value: unknown): value is CohortScope {
  return value === 'system' || value === 'category'
}

export function isCourseRole(value: unknown): value is CourseRole {
  return value === 'student' || value === 'teacher'
}

export function isCohort(value: unknown): value is Cohort {
  if (!isPlainRecord(value)) {
    return false
  }
  return (
    typeof value['id'] === 'string' &&
    typeof value['name'] === 'string' &&
    isOptionalString(value['id_number']) &&
    typeof value['description'] === 'string' &&
    isCohortScope(value['scope']) &&
    isOptionalString(value['category_id']) &&
    typeof value['visible'] === 'boolean' &&
    typeof value['member_count'] === 'number' &&
    isOptionalString(value['created_by']) &&
    typeof value['created_at'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}

export function isCohortList(value: unknown): value is CohortList {
  return (
    isPlainRecord(value) &&
    isPage(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isCohort)
  )
}

export function isCohortMember(value: unknown): value is CohortMember {
  if (!isPlainRecord(value)) {
    return false
  }
  return (
    typeof value['user_id'] === 'string' &&
    typeof value['username'] === 'string' &&
    typeof value['full_name'] === 'string' &&
    isOptionalString(value['email']) &&
    isOptionalString(value['avatar_url']) &&
    typeof value['is_active'] === 'boolean' &&
    typeof value['added_at'] === 'string'
  )
}

export function isCohortMemberList(value: unknown): value is CohortMemberList {
  return (
    isPlainRecord(value) &&
    isPage(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isCohortMember)
  )
}

export function isAddCohortMembersResponse(value: unknown): value is AddCohortMembersResponse {
  if (!isPlainRecord(value)) {
    return false
  }
  return (
    typeof value['added_count'] === 'number' &&
    typeof value['already_member_count'] === 'number' &&
    isStringArray(value['added_user_ids'])
  )
}

export function isRemoveCohortMembersResponse(value: unknown): value is RemoveCohortMembersResponse {
  if (!isPlainRecord(value)) {
    return false
  }
  return typeof value['removed_count'] === 'number' && isStringArray(value['removed_user_ids'])
}

export function isCourseCohortSync(value: unknown): value is CourseCohortSync {
  if (!isPlainRecord(value)) {
    return false
  }
  return (
    typeof value['id'] === 'string' &&
    typeof value['course_id'] === 'string' &&
    typeof value['cohort_id'] === 'string' &&
    typeof value['cohort_name'] === 'string' &&
    isOptionalString(value['cohort_id_number']) &&
    isCohortScope(value['cohort_scope']) &&
    isOptionalString(value['cohort_category_id']) &&
    typeof value['member_count'] === 'number' &&
    isCourseRole(value['role_slug']) &&
    isOptionalString(value['created_by']) &&
    typeof value['created_at'] === 'string'
  )
}

export function isCourseCohortSyncList(value: unknown): value is CourseCohortSyncList {
  return (
    isPlainRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isCourseCohortSync)
  )
}

export function isUserCandidate(value: unknown): value is UserCandidate {
  if (!isPlainRecord(value)) {
    return false
  }
  return (
    typeof value['id'] === 'string' &&
    typeof value['username'] === 'string' &&
    typeof value['full_name'] === 'string' &&
    isOptionalString(value['email']) &&
    isOptionalString(value['avatar_url'])
  )
}

export function isUserCandidateList(value: unknown): value is UserCandidateList {
  return (
    isPlainRecord(value) &&
    isPage(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isUserCandidate)
  )
}
