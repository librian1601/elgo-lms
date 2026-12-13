import type {
  Category,
  CategoryList,
  Course,
  CourseDetail,
  CourseImageUploadResponse,
  CourseList,
  CourseTagList,
  Enrollment,
  EnrollmentList,
  Section,
  SectionList,
  UserCandidate,
  UserCandidateList,
} from './types.ts'

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function isCategory(value: unknown): value is Category {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['name'] === 'string' &&
    typeof value['slug'] === 'string' &&
    typeof value['sort_order'] === 'number' &&
    typeof value['is_visible'] === 'boolean'
  )
}

export function isCategoryList(value: unknown): value is CategoryList {
  return isRecord(value) && Array.isArray(value['items']) && value['items'].every(isCategory)
}

export function isCourse(value: unknown): value is Course {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['category_id'] === 'string' &&
    typeof value['code'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['status'] === 'string' &&
    typeof value['visible'] === 'boolean' &&
    typeof value['course_format'] === 'string' &&
    typeof value['max_upload_bytes'] === 'number' &&
    Array.isArray(value['tags']) &&
    typeof value['self_enrol_enabled'] === 'boolean' &&
    typeof value['has_enrollment_key'] === 'boolean'
  )
}

export function isCourseImageUploadResponse(value: unknown): value is CourseImageUploadResponse {
  return (
    isRecord(value) &&
    typeof value['image_url'] === 'string' &&
    typeof value['content_type'] === 'string' &&
    typeof value['file_size'] === 'number'
  )
}

export function isCourseTagList(value: unknown): value is CourseTagList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every((item): item is string => typeof item === 'string')
  )
}

export function isSection(value: unknown): value is Section {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['position'] === 'number' &&
    typeof value['is_visible'] === 'boolean'
  )
}

export function isSectionList(value: unknown): value is SectionList {
  return isRecord(value) && Array.isArray(value['items']) && value['items'].every(isSection)
}

export function isCourseDetail(value: unknown): value is CourseDetail {
  if (!isRecord(value)) {
    return false
  }
  const sections = value['sections']
  return Array.isArray(sections) && sections.every(isSection) && isCourse(value)
}

function isPage(value: Record<string, unknown>): boolean {
  return (
    typeof value['total'] === 'number' &&
    typeof value['limit'] === 'number' &&
    typeof value['offset'] === 'number'
  )
}

export function isCourseList(value: unknown): value is CourseList {
  return (
    isRecord(value) && isPage(value) && Array.isArray(value['items']) && value['items'].every(isCourse)
  )
}

export function isEnrollment(value: unknown): value is Enrollment {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['user_id'] === 'string' &&
    typeof value['role_slug'] === 'string' &&
    typeof value['status'] === 'string'
  )
}

export function isEnrollmentList(value: unknown): value is EnrollmentList {
  return (
    isRecord(value) &&
    isPage(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isEnrollment)
  )
}

export function isUserCandidate(value: unknown): value is UserCandidate {
  if (!isRecord(value)) {
    return false
  }
  const email = value['email']
  const avatarUrl = value['avatar_url']
  return (
    typeof value['id'] === 'string' &&
    typeof value['username'] === 'string' &&
    typeof value['full_name'] === 'string' &&
    (email === undefined || typeof email === 'string') &&
    (avatarUrl === undefined || typeof avatarUrl === 'string')
  )
}

export function isUserCandidateList(value: unknown): value is UserCandidateList {
  return (
    isRecord(value) &&
    isPage(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isUserCandidate)
  )
}
