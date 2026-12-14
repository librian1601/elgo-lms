import { isRecord } from '../../api/types.ts'
import type {
  ActivityCompletionRule,
  ActivityCompletionState,
  ActivityPrerequisitesResponse,
  AsyncJobAcceptedResponse,
  BackgroundJob,
  BackgroundJobCounts,
  BackgroundJobList,
  BackgroundJobStatus,
  CompletionReportActivity,
  CompletionReportStudentRow,
  CompletionRuleMode,
  CompletionSource,
  CompletionStatus,
  CourseActivityCompletion,
  CourseCompletionReport,
  CourseCompletionSummary,
  PrerequisiteSummary,
} from './types.ts'

function isCompletionRuleMode(value: unknown): value is CompletionRuleMode {
  return value === 'none' || value === 'manual' || value === 'auto'
}

function isCompletionStatus(value: unknown): value is CompletionStatus {
  return value === 'incomplete' || value === 'completed'
}

function isCompletionSource(value: unknown): value is CompletionSource {
  return value === 'manual' || value === 'auto'
}

function isBackgroundJobStatus(value: unknown): value is BackgroundJobStatus {
  return (
    value === 'queued' || value === 'running' || value === 'completed' || value === 'failed'
  )
}

function isOptionalNullableNumber(value: unknown): boolean {
  return value === undefined || value === null || typeof value === 'number'
}

function isOptionalNullableString(value: unknown): boolean {
  return value === undefined || value === null || typeof value === 'string'
}

export function isActivityCompletionRule(value: unknown): value is ActivityCompletionRule {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['activity_id'] === 'string' &&
    isCompletionRuleMode(value['mode']) &&
    typeof value['require_view'] === 'boolean' &&
    typeof value['require_submit'] === 'boolean' &&
    typeof value['require_grade'] === 'boolean' &&
    isOptionalNullableNumber(value['min_grade_percent'])
  )
}

export function isActivityPrerequisitesResponse(
  value: unknown,
): value is ActivityPrerequisitesResponse {
  if (!isRecord(value)) {
    return false
  }
  const ids = value['prerequisite_activity_ids']
  return (
    typeof value['activity_id'] === 'string' &&
    Array.isArray(ids) &&
    ids.every((id) => typeof id === 'string')
  )
}

export function isActivityCompletionState(value: unknown): value is ActivityCompletionState {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['activity_id'] === 'string' &&
    isCompletionStatus(value['status']) &&
    isCompletionSource(value['source']) &&
    isOptionalNullableString(value['completed_at'])
  )
}

function isPrerequisiteSummary(value: unknown): value is PrerequisiteSummary {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['id'] === 'string' &&
    typeof value['kind'] === 'string' &&
    typeof value['title'] === 'string'
  )
}

function isCourseActivityCompletion(value: unknown): value is CourseActivityCompletion {
  if (!isRecord(value)) {
    return false
  }
  const prereqIds = value['prerequisite_ids']
  const unmet = value['unmet_prerequisites']
  return (
    typeof value['activity_id'] === 'string' &&
    isActivityCompletionRule(value['rule']) &&
    isCompletionStatus(value['status']) &&
    isCompletionSource(value['source']) &&
    isOptionalNullableString(value['completed_at']) &&
    Array.isArray(prereqIds) &&
    prereqIds.every((id) => typeof id === 'string') &&
    typeof value['locked'] === 'boolean' &&
    Array.isArray(unmet) &&
    unmet.every(isPrerequisiteSummary)
  )
}

export function isCourseCompletionSummary(value: unknown): value is CourseCompletionSummary {
  if (!isRecord(value)) {
    return false
  }
  const activities = value['activities']
  return (
    typeof value['course_id'] === 'string' &&
    typeof value['completion_enabled'] === 'boolean' &&
    typeof value['show_completion_conditions'] === 'boolean' &&
    typeof value['tracked_count'] === 'number' &&
    typeof value['completed_count'] === 'number' &&
    typeof value['progress_percent'] === 'number' &&
    Array.isArray(activities) &&
    activities.every(isCourseActivityCompletion)
  )
}

function isReportActivity(value: unknown): value is CompletionReportActivity {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['id'] === 'string' &&
    typeof value['kind'] === 'string' &&
    typeof value['title'] === 'string' &&
    isCompletionRuleMode(value['mode'])
  )
}

function isParticipant(value: unknown): boolean {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['id'] === 'string' &&
    typeof value['username'] === 'string' &&
    typeof value['full_name'] === 'string' &&
    isOptionalNullableString(value['email'])
  )
}

function isReportStudentRow(value: unknown): value is CompletionReportStudentRow {
  if (!isRecord(value)) {
    return false
  }
  const completions = value['completions']
  return (
    isParticipant(value['user']) &&
    typeof value['tracked_count'] === 'number' &&
    typeof value['completed_count'] === 'number' &&
    typeof value['progress_percent'] === 'number' &&
    Array.isArray(completions) &&
    completions.every(isActivityCompletionState)
  )
}

export function isCourseCompletionReport(value: unknown): value is CourseCompletionReport {
  if (!isRecord(value)) {
    return false
  }
  const activities = value['activities']
  const students = value['students']
  return (
    typeof value['course_id'] === 'string' &&
    typeof value['completion_enabled'] === 'boolean' &&
    Array.isArray(activities) &&
    activities.every(isReportActivity) &&
    Array.isArray(students) &&
    students.every(isReportStudentRow)
  )
}

export function isAsyncJobAcceptedResponse(value: unknown): value is AsyncJobAcceptedResponse {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['job_id'] === 'string' &&
    typeof value['job_type'] === 'string' &&
    isBackgroundJobStatus(value['status'])
  )
}

export function isBackgroundJob(value: unknown): value is BackgroundJob {
  if (!isRecord(value)) {
    return false
  }
  const result = value['result']
  return (
    typeof value['id'] === 'string' &&
    typeof value['job_type'] === 'string' &&
    isBackgroundJobStatus(value['status']) &&
    (result === undefined || result === null || isRecord(result)) &&
    isOptionalNullableString(value['error_message']) &&
    typeof value['attempts'] === 'number' &&
    typeof value['max_attempts'] === 'number' &&
    isOptionalNullableString(value['created_by']) &&
    isOptionalNullableString(value['started_at']) &&
    isOptionalNullableString(value['finished_at']) &&
    typeof value['created_at'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}

function isBackgroundJobCounts(value: unknown): value is BackgroundJobCounts {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['queued'] === 'number' &&
    typeof value['running'] === 'number' &&
    typeof value['completed'] === 'number' &&
    typeof value['failed'] === 'number'
  )
}

export function isBackgroundJobList(value: unknown): value is BackgroundJobList {
  if (!isRecord(value)) {
    return false
  }
  const items = value['items']
  return (
    Array.isArray(items) &&
    items.every(isBackgroundJob) &&
    typeof value['total'] === 'number' &&
    typeof value['limit'] === 'number' &&
    typeof value['offset'] === 'number' &&
    isBackgroundJobCounts(value['counts'])
  )
}
