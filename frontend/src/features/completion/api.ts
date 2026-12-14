import { apiRequest } from '../../api/client.ts'
import {
  isActivityCompletionRule,
  isActivityCompletionState,
  isActivityPrerequisitesResponse,
  isBackgroundJob,
  isBackgroundJobList,
  isCourseCompletionReport,
  isCourseCompletionSummary,
} from './guards.ts'
import type {
  ActivityCompletionRule,
  ActivityCompletionState,
  ActivityPrerequisitesResponse,
  BackgroundJob,
  BackgroundJobList,
  BackgroundJobStatus,
  CourseCompletionReport,
  CourseCompletionSummary,
  SetActivityCompletionRuleRequest,
  SetActivityPrerequisitesRequest,
  SetManualCompletionRequest,
} from './types.ts'

export function setActivityCompletionRule(
  activityId: string,
  jsonBody: SetActivityCompletionRuleRequest,
): Promise<ActivityCompletionRule> {
  return apiRequest(`/api/v1/activities/${encodeURIComponent(activityId)}/completion-rule`, {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isActivityCompletionRule,
  })
}

export function setActivityPrerequisites(
  activityId: string,
  jsonBody: SetActivityPrerequisitesRequest,
): Promise<ActivityPrerequisitesResponse> {
  return apiRequest(`/api/v1/activities/${encodeURIComponent(activityId)}/prerequisites`, {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isActivityPrerequisitesResponse,
  })
}

export function setManualActivityCompletion(
  activityId: string,
  jsonBody: SetManualCompletionRequest,
): Promise<ActivityCompletionState> {
  return apiRequest(`/api/v1/activities/${encodeURIComponent(activityId)}/completion`, {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isActivityCompletionState,
  })
}

export function recordActivityView(activityId: string): Promise<ActivityCompletionState> {
  return apiRequest(`/api/v1/activities/${encodeURIComponent(activityId)}/view`, {
    method: 'POST',
    auth: true,
    validate: isActivityCompletionState,
  })
}

export function getCourseCompletion(
  courseId: string,
  signal?: AbortSignal,
): Promise<CourseCompletionSummary> {
  return apiRequest(`/api/v1/courses/${encodeURIComponent(courseId)}/completion`, {
    auth: true,
    signal,
    validate: isCourseCompletionSummary,
  })
}

export function getCourseCompletionReport(
  courseId: string,
  signal?: AbortSignal,
): Promise<CourseCompletionReport> {
  return apiRequest(`/api/v1/courses/${encodeURIComponent(courseId)}/completion/report`, {
    auth: true,
    signal,
    validate: isCourseCompletionReport,
  })
}

export function getBackgroundJob(jobId: string, signal?: AbortSignal): Promise<BackgroundJob> {
  return apiRequest(`/api/v1/jobs/${encodeURIComponent(jobId)}`, {
    auth: true,
    signal,
    validate: isBackgroundJob,
  })
}

export interface ListAdminJobsParams {
  readonly status?: BackgroundJobStatus
  readonly jobType?: string
  readonly limit?: number
  readonly offset?: number
}

export function listBackgroundJobs(
  params: ListAdminJobsParams = {},
  signal?: AbortSignal,
): Promise<BackgroundJobList> {
  const search = new URLSearchParams()
  if (params.status !== undefined) {
    search.set('status', params.status)
  }
  if (params.jobType !== undefined && params.jobType.trim() !== '') {
    search.set('job_type', params.jobType.trim())
  }
  if (params.limit !== undefined) {
    search.set('limit', String(params.limit))
  }
  if (params.offset !== undefined) {
    search.set('offset', String(params.offset))
  }
  const query = search.toString()
  return apiRequest(`/api/v1/admin/jobs${query !== '' ? `?${query}` : ''}`, {
    auth: true,
    signal,
    validate: isBackgroundJobList,
  })
}
