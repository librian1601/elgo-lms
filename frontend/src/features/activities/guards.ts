import type {
  Activity,
  ActivityDetail,
  ActivityList,
  ActivityModule,
  ActivityModuleList,
  AssignmentDetail,
  Submission,
  SubmissionList,
} from './types.ts'

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function isActivityModule(value: unknown): value is ActivityModule {
  return (
    isRecord(value) &&
    typeof value['type'] === 'string' &&
    typeof value['kind'] === 'string' &&
    (value['category'] === 'activity' || value['category'] === 'resource') &&
    typeof value['default_order'] === 'number' &&
    typeof value['name_key'] === 'string' &&
    typeof value['description_key'] === 'string' &&
    typeof value['tips_key'] === 'string' &&
    typeof value['required_capability'] === 'string' &&
    typeof value['starred'] === 'boolean'
  )
}

export function isActivityModuleList(value: unknown): value is ActivityModuleList {
  return isRecord(value) && Array.isArray(value['items']) && value['items'].every(isActivityModule)
}

export function isActivity(value: unknown): value is Activity {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['course_id'] === 'string' &&
    typeof value['section_id'] === 'string' &&
    typeof value['kind'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['position'] === 'number' &&
    typeof value['is_visible'] === 'boolean'
  )
}

export function isActivityList(value: unknown): value is ActivityList {
  return isRecord(value) && Array.isArray(value['items']) && value['items'].every(isActivity)
}

export function isActivityDetail(value: unknown): value is ActivityDetail {
  return isActivity(value)
}

export function isAssignmentDetail(value: unknown): value is AssignmentDetail {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['instructions'] === 'string' &&
    typeof value['submission_type'] === 'string' &&
    typeof value['max_score'] === 'number' &&
    typeof value['allow_late'] === 'boolean' &&
    typeof value['max_file_size_bytes'] === 'number'
  )
}

export function isSubmission(value: unknown): value is Submission {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['user_id'] === 'string' &&
    typeof value['status'] === 'string' &&
    typeof value['text_content'] === 'string' &&
    typeof value['submitted_at'] === 'string' &&
    typeof value['is_late'] === 'boolean' &&
    typeof value['feedback'] === 'string'
  )
}

export function isSubmissionList(value: unknown): value is SubmissionList {
  return (
    isRecord(value) &&
    typeof value['total'] === 'number' &&
    Array.isArray(value['items']) &&
    value['items'].every(isSubmission)
  )
}
