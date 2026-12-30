import { apiDownload, apiRequest } from '../../api/client.ts'
import type { ApiRequestOptions, DownloadedFile } from '../../api/client.ts'
import { API_BASE_URL, ApiError, isEmptyPayload } from '../../api/types.ts'
import {
  isActivity,
  isActivityDetail,
  isActivityList,
  isActivityModuleList,
  isAssignmentDetail,
  isBookChapter,
  isBookChapterList,
  isCourseMediaUpload,
  isFolderFileList,
  isSubmission,
  isSubmissionList,
} from './guards.ts'
import type {
  Activity,
  ActivityDetail,
  ActivityList,
  ActivityModuleList,
  AssignmentDetail,
  BookChapter,
  BookChapterList,
  CourseMediaUpload,
  CreateActivityRequest,
  CreateAssignmentRequest,
  CreateBookChapterRequest,
  FolderFileList,
  GradeSubmissionRequest,
  MoveActivityRequest,
  NewFileActivity,
  NewSubmission,
  ReorderBookChaptersRequest,
  ReorderFolderFilesRequest,
  Submission,
  SubmissionList,
  SubmissionStatus,
  UpdateActivityRequest,
  UpdateAssignmentRequest,
  UpdateBookChapterRequest,
} from './types.ts'

const id = encodeURIComponent

const sectionPath = (courseId: string, sectionId: string): string =>
  `/api/v1/courses/${id(courseId)}/sections/${id(sectionId)}`
const activityPath = (activityId: string): string => `/api/v1/activities/${id(activityId)}`
const assignmentPath = (assignmentId: string): string => `/api/v1/assignments/${id(assignmentId)}`

function read<T>(
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  signal?: AbortSignal,
): Promise<T> {
  return apiRequest<T>(path, { auth: true, signal, validate })
}

function send<T>(
  method: 'POST' | 'PUT' | 'PATCH',
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  body: { readonly json: unknown } | { readonly form: FormData },
): Promise<T> {
  return apiRequest<T>(path, {
    method,
    auth: true,
    validate,
    // The browser writes the multipart Content-Type itself, with its boundary.
    ...('form' in body ? { body: body.form } : { jsonBody: body.json }),
  })
}

/** Download URLs are signed and, from the local driver, relative to the API. */
export function resolveDownloadUrl(url: string): string {
  return url.startsWith('/') ? `${API_BASE_URL}${url}` : url
}

// Activity Registry & Stars

export function listActivityModules(signal?: AbortSignal): Promise<ActivityModuleList> {
  return read('/api/v1/activity-modules', isActivityModuleList, signal)
}

export async function starActivityModule(moduleType: string): Promise<void> {
  await apiRequest<undefined>(`/api/v1/activity-modules/${id(moduleType)}/star`, {
    method: 'PUT',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export async function unstarActivityModule(moduleType: string): Promise<void> {
  await apiRequest<undefined>(`/api/v1/activity-modules/${id(moduleType)}/star`, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

// Activities

export function listCourseActivities(courseId: string, signal?: AbortSignal): Promise<ActivityList> {
  return read(`/api/v1/courses/${id(courseId)}/activities`, isActivityList, signal)
}

export function createActivity(
  courseId: string,
  sectionId: string,
  body: CreateActivityRequest,
): Promise<ActivityDetail> {
  return send('POST', `${sectionPath(courseId, sectionId)}/activities`, isActivityDetail, {
    json: body,
  })
}

export function uploadFileActivity(
  courseId: string,
  sectionId: string,
  input: NewFileActivity,
): Promise<ActivityDetail> {
  const form = new FormData()
  form.set('title', input.title)
  form.set('summary', input.summary ?? '')
  form.set('is_visible', String(input.is_visible))
  form.set('file', input.file)
  return send('POST', `${sectionPath(courseId, sectionId)}/activities/file`, isActivityDetail, {
    form,
  })
}

export function getActivity(activityId: string, signal?: AbortSignal): Promise<ActivityDetail> {
  return read(activityPath(activityId), isActivityDetail, signal)
}

export function updateActivity(
  activityId: string,
  body: UpdateActivityRequest,
): Promise<ActivityDetail> {
  return send('PATCH', activityPath(activityId), isActivityDetail, { json: body })
}

export async function deleteActivity(activityId: string): Promise<void> {
  await apiRequest<undefined>(activityPath(activityId), {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

/** Moves an activity within its section or to another one of its course. */
export function moveActivity(activityId: string, body: MoveActivityRequest): Promise<Activity> {
  return send('POST', `${activityPath(activityId)}/move`, isActivity, { json: body })
}

// Assignments

export function createAssignment(
  courseId: string,
  sectionId: string,
  body: CreateAssignmentRequest,
): Promise<AssignmentDetail> {
  return send('POST', `${sectionPath(courseId, sectionId)}/assignments`, isAssignmentDetail, {
    json: body,
  })
}

export function getAssignment(
  assignmentId: string,
  signal?: AbortSignal,
): Promise<AssignmentDetail> {
  return read(assignmentPath(assignmentId), isAssignmentDetail, signal)
}

export function updateAssignment(
  assignmentId: string,
  body: UpdateAssignmentRequest,
): Promise<AssignmentDetail> {
  return send('PATCH', assignmentPath(assignmentId), isAssignmentDetail, { json: body })
}

/** Replaces the whole submission: a text or file left out is removed. */
export function submitAssignment(assignmentId: string, input: NewSubmission): Promise<Submission> {
  const form = new FormData()
  if (input.text_content !== undefined) {
    form.set('text_content', input.text_content)
  }
  if (input.file !== undefined) {
    form.set('file', input.file)
  }
  return send('PUT', `${assignmentPath(assignmentId)}/submissions/me`, isSubmission, { form })
}

/** Null when the caller has not submitted. */
export async function getMySubmission(
  assignmentId: string,
  signal?: AbortSignal,
): Promise<Submission | null> {
  try {
    return await read(`${assignmentPath(assignmentId)}/submissions/me`, isSubmission, signal)
  } catch (error: unknown) {
    if (error instanceof ApiError && error.status === 404) {
      return null
    }
    throw error
  }
}

export interface ListSubmissionsParams {
  readonly limit: number
  readonly offset: number
  readonly status?: SubmissionStatus
  /** Keeps the submissions of one group's members. */
  readonly groupId?: string
}

export function listSubmissions(
  assignmentId: string,
  params: ListSubmissionsParams,
  signal?: AbortSignal,
): Promise<SubmissionList> {
  const query = new URLSearchParams({
    limit: String(params.limit),
    offset: String(params.offset),
  })
  if (params.status !== undefined) {
    query.set('status', params.status)
  }
  if (params.groupId !== undefined && params.groupId !== '') {
    query.set('group_id', params.groupId)
  }
  return read(
    `${assignmentPath(assignmentId)}/submissions?${query.toString()}`,
    isSubmissionList,
    signal,
  )
}

/**
 * The newest version of one submission. There is no read for a single one, and
 * a resubmission moves it to another place in the list, so this walks the pages.
 */
export async function findSubmission(
  assignmentId: string,
  submissionId: string,
): Promise<Submission | null> {
  const limit = 100
  for (let offset = 0; ; offset += limit) {
    const page = await listSubmissions(assignmentId, { limit, offset })
    const found = page.items.find((item) => item.id === submissionId)
    if (found !== undefined) {
      return found
    }
    if (offset + limit >= page.total) {
      return null
    }
  }
}

export function gradeSubmission(
  assignmentId: string,
  submissionId: string,
  body: GradeSubmissionRequest,
): Promise<Submission> {
  return send(
    'PUT',
    `${assignmentPath(assignmentId)}/submissions/${id(submissionId)}/grade`,
    isSubmission,
    { json: body },
  )
}

// Inline Course Media

export function uploadCourseMedia(courseId: string, file: File): Promise<CourseMediaUpload> {
  const form = new FormData()
  form.set('file', file)
  return send('POST', `/api/v1/courses/${id(courseId)}/media`, isCourseMediaUpload, { form })
}

// Folder Files

export function listFolderFiles(
  activityId: string,
  signal?: AbortSignal,
): Promise<FolderFileList> {
  return read(`${activityPath(activityId)}/folder/files`, isFolderFileList, signal)
}

export function uploadFolderFiles(
  activityId: string,
  files: readonly File[],
): Promise<FolderFileList> {
  const form = new FormData()
  for (const file of files) {
    form.append('file', file)
  }
  return send('POST', `${activityPath(activityId)}/folder/files`, isFolderFileList, { form })
}

export async function deleteFolderFile(activityId: string, fileId: string): Promise<void> {
  await apiRequest<undefined>(`${activityPath(activityId)}/folder/files/${id(fileId)}`, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export function reorderFolderFiles(
  activityId: string,
  body: ReorderFolderFilesRequest,
): Promise<FolderFileList> {
  return send('PUT', `${activityPath(activityId)}/folder/files/reorder`, isFolderFileList, {
    json: body,
  })
}

export function downloadFolderZip(
  activityId: string,
  signal?: AbortSignal,
): Promise<DownloadedFile> {
  return apiDownload(`${activityPath(activityId)}/folder/download-zip`, {
    accept: 'application/zip',
    signal,
  })
}

// Book Chapters

export function listBookChapters(
  activityId: string,
  signal?: AbortSignal,
): Promise<BookChapterList> {
  return read(`${activityPath(activityId)}/chapters`, isBookChapterList, signal)
}

export function createBookChapter(
  activityId: string,
  body: CreateBookChapterRequest,
): Promise<BookChapter> {
  return send('POST', `${activityPath(activityId)}/chapters`, isBookChapter, { json: body })
}

export function updateBookChapter(
  activityId: string,
  chapterId: string,
  body: UpdateBookChapterRequest,
): Promise<BookChapter> {
  return send(
    'PATCH',
    `${activityPath(activityId)}/chapters/${id(chapterId)}`,
    isBookChapter,
    { json: body },
  )
}

export async function deleteBookChapter(activityId: string, chapterId: string): Promise<void> {
  await apiRequest<undefined>(`${activityPath(activityId)}/chapters/${id(chapterId)}`, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export function reorderBookChapters(
  activityId: string,
  body: ReorderBookChaptersRequest,
): Promise<BookChapterList> {
  return send('PUT', `${activityPath(activityId)}/chapters/reorder`, isBookChapterList, {
    json: body,
  })
}
