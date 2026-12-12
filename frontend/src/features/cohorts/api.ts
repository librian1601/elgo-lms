import { apiRequest } from '../../api/client.ts'
import type { ApiRequestOptions } from '../../api/client.ts'
import { isEmptyPayload } from '../../api/types.ts'
import {
  isAddCohortMembersResponse,
  isCohort,
  isCohortList,
  isCohortMemberList,
  isCourseCohortSync,
  isCourseCohortSyncList,
  isRemoveCohortMembersResponse,
  isUserCandidateList,
} from './guards.ts'
import type {
  AddCohortMembersResponse,
  BulkCohortMembersRequest,
  Cohort,
  CohortList,
  CohortMemberList,
  CohortScope,
  CourseCohortSync,
  CourseCohortSyncList,
  CreateCohortRequest,
  CreateCourseCohortSyncRequest,
  RemoveCohortMembersResponse,
  UpdateCohortRequest,
  UserCandidateList,
} from './types.ts'

export interface ListCohortsParams {
  readonly scope?: CohortScope
  readonly categoryId?: string
  readonly courseId?: string
  readonly includeHidden?: boolean
  readonly q?: string
  readonly limit: number
  readonly offset: number
}

export interface ListCohortMembersParams {
  readonly q?: string
  readonly limit: number
  readonly offset: number
}

export interface SearchCandidatesParams {
  readonly q: string
  readonly limit: number
  readonly offset: number
}

const cohortPath = (id: string): string => `/api/v1/cohorts/${encodeURIComponent(id)}`
const courseSyncsPath = (courseId: string): string =>
  `/api/v1/courses/${encodeURIComponent(courseId)}/cohort-syncs`

function send<T>(
  method: 'POST' | 'PATCH',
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

export function listCohorts(params: ListCohortsParams, signal?: AbortSignal): Promise<CohortList> {
  const query = new URLSearchParams({
    limit: String(params.limit),
    offset: String(params.offset),
  })
  if (params.scope !== undefined) {
    query.set('scope', params.scope)
  }
  if (params.categoryId !== undefined && params.categoryId !== '') {
    query.set('category_id', params.categoryId)
  }
  if (params.courseId !== undefined && params.courseId !== '') {
    query.set('course_id', params.courseId)
  }
  if (params.includeHidden === true) {
    query.set('include_hidden', 'true')
  }
  const search = params.q?.trim()
  if (search !== undefined && search !== '') {
    query.set('q', search)
  }
  return apiRequest<CohortList>(`/api/v1/cohorts?${query.toString()}`, {
    auth: true,
    signal,
    validate: isCohortList,
  })
}

export function getCohort(id: string, signal?: AbortSignal): Promise<Cohort> {
  return apiRequest<Cohort>(cohortPath(id), {
    auth: true,
    signal,
    validate: isCohort,
  })
}

export function createCohort(body: CreateCohortRequest): Promise<Cohort> {
  return send('POST', '/api/v1/cohorts', isCohort, body)
}

export function updateCohort(id: string, body: UpdateCohortRequest): Promise<Cohort> {
  return send('PATCH', cohortPath(id), isCohort, body)
}

export function deleteCohort(id: string): Promise<void> {
  return remove(cohortPath(id))
}

export function listCohortMembers(
  cohortId: string,
  params: ListCohortMembersParams,
  signal?: AbortSignal,
): Promise<CohortMemberList> {
  const query = new URLSearchParams({
    limit: String(params.limit),
    offset: String(params.offset),
  })
  const search = params.q?.trim()
  if (search !== undefined && search !== '') {
    query.set('q', search)
  }
  return apiRequest<CohortMemberList>(`${cohortPath(cohortId)}/members?${query.toString()}`, {
    auth: true,
    signal,
    validate: isCohortMemberList,
  })
}

export function addCohortMembers(
  cohortId: string,
  body: BulkCohortMembersRequest,
): Promise<AddCohortMembersResponse> {
  return send('POST', `${cohortPath(cohortId)}/members`, isAddCohortMembersResponse, body)
}

export function removeCohortMembers(
  cohortId: string,
  body: BulkCohortMembersRequest,
): Promise<RemoveCohortMembersResponse> {
  return send(
    'POST',
    `${cohortPath(cohortId)}/members/remove`,
    isRemoveCohortMembersResponse,
    body,
  )
}

export function removeCohortMember(cohortId: string, userId: string): Promise<void> {
  return remove(`${cohortPath(cohortId)}/members/${encodeURIComponent(userId)}`)
}

export function searchCohortCandidates(
  cohortId: string,
  params: SearchCandidatesParams,
  signal?: AbortSignal,
): Promise<UserCandidateList> {
  const query = new URLSearchParams({
    q: params.q.trim(),
    limit: String(params.limit),
    offset: String(params.offset),
  })
  return apiRequest<UserCandidateList>(`${cohortPath(cohortId)}/candidates?${query.toString()}`, {
    auth: true,
    signal,
    validate: isUserCandidateList,
  })
}

export function listCourseCohortSyncs(
  courseId: string,
  signal?: AbortSignal,
): Promise<CourseCohortSyncList> {
  return apiRequest<CourseCohortSyncList>(courseSyncsPath(courseId), {
    auth: true,
    signal,
    validate: isCourseCohortSyncList,
  })
}

export function createCourseCohortSync(
  courseId: string,
  body: CreateCourseCohortSyncRequest,
): Promise<CourseCohortSync> {
  return send('POST', courseSyncsPath(courseId), isCourseCohortSync, body)
}

export function deleteCourseCohortSync(courseId: string, syncId: string): Promise<void> {
  return remove(`${courseSyncsPath(courseId)}/${encodeURIComponent(syncId)}`)
}
