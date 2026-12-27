import { apiRequest } from '../../../api/client.ts'
import { isImscpDetail, isImscpProgress, isPackageLaunch } from './guards.ts'
import type { ImscpChange, ImscpDetail, ImscpProgress, NewImscp, PackageLaunch } from './types.ts'

const imscpPath = (activityId: string) => `/api/v1/imscp/${encodeURIComponent(activityId)}`

function toForm(input: ImscpChange): FormData {
  const form = new FormData()
  form.set('title', input.title)
  form.set('summary', input.summary)
  form.set('is_visible', String(input.is_visible))
  if (input.file !== undefined) {
    form.set('file', input.file)
  }
  return form
}

export function createImscp(
  courseId: string,
  sectionId: string,
  input: NewImscp,
): Promise<ImscpDetail> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/imscp`,
    { method: 'POST', auth: true, body: toForm(input), validate: isImscpDetail },
  )
}

export function getImscp(activityId: string, signal?: AbortSignal): Promise<ImscpDetail> {
  return apiRequest(imscpPath(activityId), { auth: true, signal, validate: isImscpDetail })
}

export function updateImscp(activityId: string, input: ImscpChange): Promise<ImscpDetail> {
  return apiRequest(imscpPath(activityId), {
    method: 'PATCH',
    auth: true,
    body: toForm(input),
    validate: isImscpDetail,
  })
}

export function launchImscp(activityId: string, signal?: AbortSignal): Promise<PackageLaunch> {
  return apiRequest(`${imscpPath(activityId)}/launch`, {
    method: 'POST',
    auth: true,
    signal,
    validate: isPackageLaunch,
  })
}

export function recordImscpProgress(activityId: string, itemId: string): Promise<ImscpProgress> {
  return apiRequest(`${imscpPath(activityId)}/progress`, {
    method: 'POST',
    auth: true,
    jsonBody: { item_id: itemId },
    validate: isImscpProgress,
  })
}
