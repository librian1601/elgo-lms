import { apiDownload, apiRequest } from '../../../api/client.ts'
import type { DownloadedFile } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import {
  isFeedback,
  isFeedbackQuestion,
  isFeedbackQuestionList,
  isFeedbackSubmissionPage,
  isFeedbackSummary,
} from './guards.ts'
import type {
  CreateFeedbackRequest,
  Feedback,
  FeedbackQuestion,
  FeedbackQuestionInput,
  FeedbackQuestionList,
  FeedbackSubmissionPage,
  FeedbackSummary,
  SubmitFeedbackRequest,
  UpdateFeedbackRequest,
} from './types.ts'

const feedbackPath = (activityId: string) => `/api/v1/feedback/${encodeURIComponent(activityId)}`
const questionPath = (activityId: string, questionId: string) =>
  `${feedbackPath(activityId)}/questions/${encodeURIComponent(questionId)}`

export function createFeedback(
  courseId: string,
  sectionId: string,
  jsonBody: CreateFeedbackRequest,
): Promise<Feedback> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/feedback`,
    { method: 'POST', auth: true, jsonBody, validate: isFeedback },
  )
}

export function getFeedback(activityId: string, signal?: AbortSignal): Promise<Feedback> {
  return apiRequest(feedbackPath(activityId), { auth: true, signal, validate: isFeedback })
}

export function updateFeedback(
  activityId: string,
  jsonBody: UpdateFeedbackRequest,
): Promise<Feedback> {
  return apiRequest(feedbackPath(activityId), {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isFeedback,
  })
}

export function createFeedbackQuestion(
  activityId: string,
  jsonBody: FeedbackQuestionInput,
): Promise<FeedbackQuestion> {
  return apiRequest(`${feedbackPath(activityId)}/questions`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isFeedbackQuestion,
  })
}

export function updateFeedbackQuestion(
  activityId: string,
  questionId: string,
  jsonBody: FeedbackQuestionInput,
): Promise<FeedbackQuestion> {
  return apiRequest(questionPath(activityId, questionId), {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isFeedbackQuestion,
  })
}

export async function deleteFeedbackQuestion(
  activityId: string,
  questionId: string,
): Promise<void> {
  await apiRequest<undefined>(questionPath(activityId, questionId), {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export function reorderFeedbackQuestions(
  activityId: string,
  questionIds: readonly string[],
): Promise<FeedbackQuestionList> {
  return apiRequest(`${feedbackPath(activityId)}/questions/reorder`, {
    method: 'PUT',
    auth: true,
    jsonBody: { question_ids: [...questionIds] },
    validate: isFeedbackQuestionList,
  })
}

export function submitFeedback(
  activityId: string,
  jsonBody: SubmitFeedbackRequest,
): Promise<Feedback> {
  return apiRequest(`${feedbackPath(activityId)}/submissions`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isFeedback,
  })
}

export function listFeedbackSubmissions(
  activityId: string,
  page: { readonly limit: number; readonly offset: number },
  signal?: AbortSignal,
): Promise<FeedbackSubmissionPage> {
  const query = new URLSearchParams({ limit: String(page.limit), offset: String(page.offset) })
  return apiRequest(`${feedbackPath(activityId)}/submissions?${query.toString()}`, {
    auth: true,
    signal,
    validate: isFeedbackSubmissionPage,
  })
}

export function getFeedbackSummary(
  activityId: string,
  signal?: AbortSignal,
): Promise<FeedbackSummary> {
  return apiRequest(`${feedbackPath(activityId)}/summary`, {
    auth: true,
    signal,
    validate: isFeedbackSummary,
  })
}

export function exportFeedbackCsv(activityId: string): Promise<DownloadedFile> {
  return apiDownload(`${feedbackPath(activityId)}/export`, { accept: 'text/csv' })
}
