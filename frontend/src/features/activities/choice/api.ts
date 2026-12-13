import { apiDownload, apiRequest } from '../../../api/client.ts'
import type { DownloadedFile } from '../../../api/client.ts'
import { isChoice } from './guards.ts'
import type {
  Choice,
  CreateChoiceRequest,
  SubmitChoiceResponseRequest,
  UpdateChoiceRequest,
} from './types.ts'

const choicePath = (activityId: string) => `/api/v1/choices/${encodeURIComponent(activityId)}`

export function createChoice(
  courseId: string,
  sectionId: string,
  jsonBody: CreateChoiceRequest,
): Promise<Choice> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/choices`,
    {
      method: 'POST',
      auth: true,
      jsonBody,
      validate: isChoice,
    },
  )
}

export function getChoice(activityId: string, signal?: AbortSignal): Promise<Choice> {
  return apiRequest(choicePath(activityId), {
    auth: true,
    signal,
    validate: isChoice,
  })
}

export function updateChoice(activityId: string, jsonBody: UpdateChoiceRequest): Promise<Choice> {
  return apiRequest(choicePath(activityId), {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isChoice,
  })
}

export function submitChoiceResponse(
  activityId: string,
  jsonBody: SubmitChoiceResponseRequest,
): Promise<Choice> {
  return apiRequest(`${choicePath(activityId)}/response`, {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isChoice,
  })
}

export function exportChoiceCsv(activityId: string): Promise<DownloadedFile> {
  return apiDownload(`${choicePath(activityId)}/export`, { accept: 'text/csv' })
}
