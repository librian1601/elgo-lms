import { apiDownload, apiRequest } from '../../../api/client.ts'
import type { DownloadedFile } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import {
  isLesson,
  isLessonAttemptDetail,
  isLessonAttemptPage,
  isLessonPage,
  isLessonPageList,
  isLessonPlayState,
  isLessonStepResult,
} from './guards.ts'
import type {
  CreateLessonRequest,
  Lesson,
  LessonAttemptDetail,
  LessonAttemptPage,
  LessonPage,
  LessonPageInput,
  LessonPageList,
  LessonPlayState,
  LessonStepInput,
  LessonStepResult,
  UpdateLessonRequest,
} from './types.ts'

const lessonPath = (activityId: string) => `/api/v1/lessons/${encodeURIComponent(activityId)}`
const pagePath = (activityId: string, pageId: string) =>
  `${lessonPath(activityId)}/pages/${encodeURIComponent(pageId)}`
const attemptPath = (activityId: string, attemptId: string) =>
  `${lessonPath(activityId)}/attempts/${encodeURIComponent(attemptId)}`

export function createLesson(
  courseId: string,
  sectionId: string,
  jsonBody: CreateLessonRequest,
): Promise<Lesson> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/lessons`,
    { method: 'POST', auth: true, jsonBody, validate: isLesson },
  )
}

export function getLesson(activityId: string, signal?: AbortSignal): Promise<Lesson> {
  return apiRequest(lessonPath(activityId), { auth: true, signal, validate: isLesson })
}

export function updateLesson(activityId: string, jsonBody: UpdateLessonRequest): Promise<Lesson> {
  return apiRequest(lessonPath(activityId), {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isLesson,
  })
}

export function listLessonPages(activityId: string, signal?: AbortSignal): Promise<LessonPageList> {
  return apiRequest(`${lessonPath(activityId)}/pages`, {
    auth: true,
    signal,
    validate: isLessonPageList,
  })
}

export function createLessonPage(
  activityId: string,
  jsonBody: LessonPageInput,
): Promise<LessonPage> {
  return apiRequest(`${lessonPath(activityId)}/pages`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isLessonPage,
  })
}

export function updateLessonPage(
  activityId: string,
  pageId: string,
  jsonBody: LessonPageInput,
): Promise<LessonPage> {
  return apiRequest(pagePath(activityId, pageId), {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isLessonPage,
  })
}

export async function deleteLessonPage(activityId: string, pageId: string): Promise<void> {
  await apiRequest<undefined>(pagePath(activityId, pageId), {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export function reorderLessonPages(
  activityId: string,
  pageIds: readonly string[],
): Promise<LessonPageList> {
  return apiRequest(`${lessonPath(activityId)}/pages/reorder`, {
    method: 'PUT',
    auth: true,
    jsonBody: { page_ids: [...pageIds] },
    validate: isLessonPageList,
  })
}

/** Resumes the attempt under way, or starts a new one. */
export function startLessonAttempt(activityId: string): Promise<LessonPlayState> {
  return apiRequest(`${lessonPath(activityId)}/attempts`, {
    method: 'POST',
    auth: true,
    validate: isLessonPlayState,
  })
}

export function playLessonAttempt(
  activityId: string,
  attemptId: string,
  signal?: AbortSignal,
): Promise<LessonPlayState> {
  return apiRequest(`${attemptPath(activityId, attemptId)}/play`, {
    auth: true,
    signal,
    validate: isLessonPlayState,
  })
}

export function submitLessonStep(
  activityId: string,
  attemptId: string,
  jsonBody: LessonStepInput,
): Promise<LessonStepResult> {
  return apiRequest(`${attemptPath(activityId, attemptId)}/steps`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isLessonStepResult,
  })
}

export function getLessonAttempt(
  activityId: string,
  attemptId: string,
  signal?: AbortSignal,
): Promise<LessonAttemptDetail> {
  return apiRequest(attemptPath(activityId, attemptId), {
    auth: true,
    signal,
    validate: isLessonAttemptDetail,
  })
}

export function listLessonAttempts(
  activityId: string,
  page: { readonly limit: number; readonly offset: number },
  signal?: AbortSignal,
): Promise<LessonAttemptPage> {
  const query = new URLSearchParams({ limit: String(page.limit), offset: String(page.offset) })
  return apiRequest(`${lessonPath(activityId)}/attempts?${query.toString()}`, {
    auth: true,
    signal,
    validate: isLessonAttemptPage,
  })
}

export function exportLessonAttemptsCsv(activityId: string): Promise<DownloadedFile> {
  return apiDownload(`${lessonPath(activityId)}/export`, { accept: 'text/csv' })
}
