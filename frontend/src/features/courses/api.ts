import { apiRequest } from '../../api/client.ts'
import type { ApiRequestOptions } from '../../api/client.ts'
import { ApiError, isEmptyPayload } from '../../api/types.ts'
import { useAuthStore } from '../../core/auth/authStore.ts'
import {
  isCategory,
  isCategoryList,
  isCourse,
  isCourseDetail,
  isCourseImageUploadResponse,
  isCourseList,
  isCourseTagList,
  isEnrollment,
  isEnrollmentList,
  isSection,
  isSectionList,
  isUserCandidateList,
} from './guards.ts'
import type {
  Category,
  CategoryList,
  Course,
  CourseDetail,
  CourseImageUploadResponse,
  CourseList,
  CourseStatus,
  CourseTagList,
  CreateCategoryRequest,
  CreateCourseRequest,
  CreateEnrollmentRequest,
  CreateSectionRequest,
  Enrollment,
  EnrollmentList,
  ReorderSectionsRequest,
  Section,
  SectionList,
  SelfEnrolRequest,
  UpdateCategoryRequest,
  UpdateCourseRequest,
  UpdateEnrollmentRequest,
  UpdateSectionRequest,
  UserCandidateList,
} from './types.ts'

export interface PageParams {
  readonly limit: number
  readonly offset: number
}

export interface ListEnrollmentsParams extends PageParams {
  /** Keeps the members of one group. */
  readonly groupId?: string
}

export interface ListCoursesParams extends PageParams {
  readonly categoryId?: string
  readonly status?: CourseStatus
  readonly search?: string
}

export interface ReadOptions {
  readonly signal?: AbortSignal
  /** Ask for the public view even when a session exists. */
  readonly anonymous?: boolean
}

const coursePath = (id: string): string => `/api/v1/courses/${encodeURIComponent(id)}`
const sectionPath = (courseId: string, sectionId: string): string =>
  `${coursePath(courseId)}/sections/${encodeURIComponent(sectionId)}`
const enrollmentPath = (courseId: string, enrollmentId: string): string =>
  `${coursePath(courseId)}/enrollments/${encodeURIComponent(enrollmentId)}`
const categoryPath = (id: string): string => `/api/v1/categories/${encodeURIComponent(id)}`

/**
 * Catalog reads accept anonymous callers. A token is attached only when one is
 * held, so a visitor never triggers the refresh flow.
 */
function readPublic<T>(
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  options: ReadOptions = {},
): Promise<T> {
  const auth = options.anonymous !== true && useAuthStore.getState().accessToken !== null
  return apiRequest<T>(path, { auth, signal: options.signal, validate })
}

function send<T>(
  method: 'POST' | 'PUT' | 'PATCH',
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  jsonBody?: unknown,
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

function pageQuery({ limit, offset }: PageParams): URLSearchParams {
  return new URLSearchParams({ limit: String(limit), offset: String(offset) })
}

// Categories

export function listCategories(
  includeHidden: boolean,
  options?: ReadOptions,
): Promise<CategoryList> {
  const query = includeHidden ? '?include_hidden=true' : ''
  return readPublic(`/api/v1/categories${query}`, isCategoryList, options)
}

export function createCategory(body: CreateCategoryRequest): Promise<Category> {
  return send('POST', '/api/v1/categories', isCategory, body)
}

export function updateCategory(id: string, body: UpdateCategoryRequest): Promise<Category> {
  return send('PATCH', categoryPath(id), isCategory, body)
}

export function deleteCategory(id: string): Promise<void> {
  return remove(categoryPath(id))
}

// Courses

export function listCourses(params: ListCoursesParams, options?: ReadOptions): Promise<CourseList> {
  const query = pageQuery(params)
  if (params.categoryId) {
    query.set('category_id', params.categoryId)
  }
  if (params.status) {
    query.set('status', params.status)
  }
  const search = params.search?.trim()
  if (search) {
    query.set('search', search)
  }
  return readPublic(`/api/v1/courses?${query.toString()}`, isCourseList, options)
}

export function listMyCourses(params: PageParams, signal?: AbortSignal): Promise<CourseList> {
  return apiRequest<CourseList>(`/api/v1/courses/mine?${pageQuery(params).toString()}`, {
    auth: true,
    signal,
    validate: isCourseList,
  })
}

export function getCourse(id: string, options?: ReadOptions): Promise<CourseDetail> {
  return readPublic(coursePath(id), isCourseDetail, options)
}

export function createCourse(body: CreateCourseRequest): Promise<CourseDetail> {
  return send('POST', '/api/v1/courses', isCourseDetail, body)
}

export function updateCourse(id: string, body: UpdateCourseRequest): Promise<Course> {
  return send('PATCH', coursePath(id), isCourse, body)
}

export function publishCourse(id: string): Promise<Course> {
  return send('POST', `${coursePath(id)}/publish`, isCourse)
}

export function archiveCourse(id: string): Promise<Course> {
  return send('POST', `${coursePath(id)}/archive`, isCourse)
}

export function deleteCourse(id: string): Promise<void> {
  return remove(coursePath(id))
}

export function uploadCourseImage(id: string, file: File): Promise<CourseImageUploadResponse> {
  const form = new FormData()
  form.append('file', file)
  return apiRequest<CourseImageUploadResponse>(`${coursePath(id)}/image`, {
    method: 'POST',
    auth: true,
    body: form,
    acceptedStatuses: [201],
    validate: isCourseImageUploadResponse,
  })
}

export function deleteCourseImage(id: string): Promise<void> {
  return remove(`${coursePath(id)}/image`)
}

export function listCourseTags(query: string, signal?: AbortSignal): Promise<CourseTagList> {
  const params = new URLSearchParams({ q: query })
  return apiRequest<CourseTagList>(`/api/v1/course-tags?${params.toString()}`, {
    method: 'GET',
    auth: true,
    signal,
    validate: isCourseTagList,
  })
}

// Sections

export function createSection(courseId: string, body: CreateSectionRequest): Promise<Section> {
  return send('POST', `${coursePath(courseId)}/sections`, isSection, body)
}

export function updateSection(
  courseId: string,
  sectionId: string,
  body: UpdateSectionRequest,
): Promise<Section> {
  return send('PATCH', sectionPath(courseId, sectionId), isSection, body)
}

export function deleteSection(courseId: string, sectionId: string): Promise<void> {
  return remove(sectionPath(courseId, sectionId))
}

export function reorderSections(
  courseId: string,
  body: ReorderSectionsRequest,
): Promise<SectionList> {
  return send('PUT', `${coursePath(courseId)}/sections/reorder`, isSectionList, body)
}

// Enrolments

export function listEnrollments(
  courseId: string,
  params: ListEnrollmentsParams,
  signal?: AbortSignal,
): Promise<EnrollmentList> {
  const query = pageQuery(params)
  if (params.groupId !== undefined && params.groupId !== '') {
    query.set('group_id', params.groupId)
  }
  return apiRequest<EnrollmentList>(`${coursePath(courseId)}/enrollments?${query.toString()}`, {
    auth: true,
    signal,
    validate: isEnrollmentList,
  })
}

/**
 * The enrolment of one user. There is no single-enrolment read, so this walks
 * the participant list; a user holds at most one enrolment per course.
 */
export async function findEnrollmentByUser(
  courseId: string,
  userId: string,
  signal?: AbortSignal,
): Promise<Enrollment> {
  const limit = 100
  for (let offset = 0; ; offset += limit) {
    const page = await listEnrollments(courseId, { limit, offset }, signal)
    const found = page.items.find((item) => item.user_id === userId)
    if (found !== undefined) {
      return found
    }
    if (offset + limit >= page.total) {
      throw new ApiError(404, 'not_found', 'Enrollment not found')
    }
  }
}

export function createEnrollment(
  courseId: string,
  body: CreateEnrollmentRequest,
): Promise<Enrollment> {
  return send('POST', `${coursePath(courseId)}/enrollments`, isEnrollment, body)
}

export function selfEnrol(courseId: string, body: SelfEnrolRequest): Promise<Enrollment> {
  return send('POST', `${coursePath(courseId)}/enrol`, isEnrollment, body)
}

export function updateEnrollment(
  courseId: string,
  enrollmentId: string,
  body: UpdateEnrollmentRequest,
): Promise<Enrollment> {
  return send('PATCH', enrollmentPath(courseId, enrollmentId), isEnrollment, body)
}

export function deleteEnrollment(courseId: string, enrollmentId: string): Promise<void> {
  return remove(enrollmentPath(courseId, enrollmentId))
}

export interface SearchEnrollmentCandidatesParams {
  readonly q: string
  readonly limit: number
  readonly offset: number
}

export function searchEnrollmentCandidates(
  courseId: string,
  params: SearchEnrollmentCandidatesParams,
  signal?: AbortSignal,
): Promise<UserCandidateList> {
  const query = new URLSearchParams({
    q: params.q.trim(),
    limit: String(params.limit),
    offset: String(params.offset),
  })
  return apiRequest<UserCandidateList>(
    `${coursePath(courseId)}/enrolments/candidates?${query.toString()}`,
    { auth: true, signal, validate: isUserCandidateList },
  )
}
