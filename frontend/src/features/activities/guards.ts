import type {
  Activity,
  ActivityDetail,
  ActivityList,
  ActivityModule,
  ActivityModuleList,
  AssignmentDetail,
  BookChapter,
  BookChapterList,
  CourseMediaUpload,
  FolderFile,
  FolderFileList,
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

export function isFolderFile(value: unknown): value is FolderFile {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['activity_id'] === 'string' &&
    typeof value['original_filename'] === 'string' &&
    typeof value['content_type'] === 'string' &&
    typeof value['size_bytes'] === 'number' &&
    typeof value['position'] === 'number' &&
    typeof value['download_url'] === 'string' &&
    typeof value['download_expires_at'] === 'string' &&
    typeof value['created_at'] === 'string'
  )
}

export function isFolderFileList(value: unknown): value is FolderFileList {
  return isRecord(value) && Array.isArray(value['items']) && value['items'].every(isFolderFile)
}

export function isBookChapter(value: unknown): value is BookChapter {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['activity_id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['content_html'] === 'string' &&
    typeof value['is_subchapter'] === 'boolean' &&
    typeof value['position'] === 'number' &&
    typeof value['hidden'] === 'boolean' &&
    typeof value['created_at'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}

export function isBookChapterList(value: unknown): value is BookChapterList {
  return isRecord(value) && Array.isArray(value['items']) && value['items'].every(isBookChapter)
}

export function isCourseMediaUpload(value: unknown): value is CourseMediaUpload {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['url'] === 'string' &&
    typeof value['content_type'] === 'string' &&
    typeof value['file_size'] === 'number' &&
    typeof value['width'] === 'number' &&
    typeof value['height'] === 'number'
  )
}
