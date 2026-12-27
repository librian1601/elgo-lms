import { apiDownload, apiRequest } from '../../../api/client.ts'
import type { DownloadedFile } from '../../../api/client.ts'
import { isScormAttempt, isScormAttemptPage, isScormDetail, isScormLaunch } from './guards.ts'
import type { SaveOperation } from './saveQueue.ts'
import type {
  NewScorm,
  ScormAttempt,
  ScormAttemptPage,
  ScormChange,
  ScormDetail,
  ScormLaunch,
} from './types.ts'

const scormPath = (activityId: string) => `/api/v1/scorm/${encodeURIComponent(activityId)}`

/** An empty field removes an optional setting; a field left out stays as it is. */
export function toScormForm(input: ScormChange): FormData {
  const form = new FormData()
  const { file, ...fields } = input
  for (const [name, value] of Object.entries(fields)) {
    if (value !== undefined) {
      form.set(name, value === null ? '' : String(value))
    }
  }
  if (file !== undefined) {
    form.set('file', file)
  }
  return form
}

export function createScorm(
  courseId: string,
  sectionId: string,
  input: NewScorm,
): Promise<ScormDetail> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/scorm`,
    { method: 'POST', auth: true, body: toScormForm(input), validate: isScormDetail },
  )
}

export function getScorm(activityId: string, signal?: AbortSignal): Promise<ScormDetail> {
  return apiRequest(scormPath(activityId), { auth: true, signal, validate: isScormDetail })
}

export function updateScorm(activityId: string, input: ScormChange): Promise<ScormDetail> {
  return apiRequest(scormPath(activityId), {
    method: 'PATCH',
    auth: true,
    body: toScormForm(input),
    validate: isScormDetail,
  })
}

/** Starts or resumes an attempt. Without an item the server chooses the next one. */
export function launchScorm(activityId: string, scoId?: string): Promise<ScormLaunch> {
  return apiRequest(`${scormPath(activityId)}/launch`, {
    method: 'POST',
    auth: true,
    jsonBody: scoId === undefined ? {} : { sco_id: scoId },
    validate: isScormLaunch,
  })
}

/** Saves what the runtime reported: some values, or the end of a SCO. */
export function saveScormAttempt(
  activityId: string,
  attemptId: string,
  operation: SaveOperation,
): Promise<ScormAttempt> {
  const { kind, scoId } = operation
  return apiRequest(
    `${scormPath(activityId)}/attempts/${encodeURIComponent(attemptId)}/${kind}`,
    {
      method: 'POST',
      auth: true,
      jsonBody:
        operation.kind === 'commit'
          ? { sco_id: scoId, values: operation.values }
          : { sco_id: scoId, terminated_by_sco: operation.bySco },
      validate: isScormAttempt,
    },
  )
}

export function listScormAttempts(
  activityId: string,
  page: { readonly limit: number; readonly offset: number },
  signal?: AbortSignal,
): Promise<ScormAttemptPage> {
  const query = new URLSearchParams({ limit: String(page.limit), offset: String(page.offset) })
  return apiRequest(`${scormPath(activityId)}/attempts?${query}`, {
    auth: true,
    signal,
    validate: isScormAttemptPage,
  })
}

export function exportScormAttemptsCsv(activityId: string): Promise<DownloadedFile> {
  return apiDownload(`${scormPath(activityId)}/export`, { accept: 'text/csv' })
}
