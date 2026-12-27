import { apiDownload, apiRequest } from '../../../api/client.ts'
import type { DownloadedFile } from '../../../api/client.ts'
import { isH5pDetail, isH5pLaunch, isH5pResult, isH5pResultPage } from './guards.ts'
import type {
  H5pChange,
  H5pDetail,
  H5pLaunch,
  H5pResult,
  H5pResultPage,
  H5pStatement,
  NewH5p,
} from './types.ts'

const h5pPath = (activityId: string) => `/api/v1/h5p/${encodeURIComponent(activityId)}`

/** An empty time removes it; a field left out stays as it is. */
function toForm({ file, ...fields }: H5pChange): FormData {
  const form = new FormData()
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

export function createH5p(courseId: string, sectionId: string, input: NewH5p): Promise<H5pDetail> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/h5p`,
    { method: 'POST', auth: true, body: toForm(input), validate: isH5pDetail },
  )
}

export function getH5p(activityId: string, signal?: AbortSignal): Promise<H5pDetail> {
  return apiRequest(h5pPath(activityId), { auth: true, signal, validate: isH5pDetail })
}

export function updateH5p(activityId: string, input: H5pChange): Promise<H5pDetail> {
  return apiRequest(h5pPath(activityId), {
    method: 'PATCH',
    auth: true,
    body: toForm(input),
    validate: isH5pDetail,
  })
}

/** Opens the content for one sitting: an address for the frame and its nonce. */
export function launchH5p(activityId: string, signal?: AbortSignal): Promise<H5pLaunch> {
  return apiRequest(`${h5pPath(activityId)}/launch`, {
    method: 'POST',
    auth: true,
    signal,
    validate: isH5pLaunch,
  })
}

/** Records what the content reported. Statements sent twice count once. */
export function sendH5pStatements(
  activityId: string,
  session: string,
  statements: readonly H5pStatement[],
): Promise<H5pResult> {
  return apiRequest(`${h5pPath(activityId)}/statements`, {
    method: 'POST',
    auth: true,
    jsonBody: { session, statements },
    validate: isH5pResult,
  })
}

export function listH5pResults(
  activityId: string,
  page: { readonly limit: number; readonly offset: number },
  signal?: AbortSignal,
): Promise<H5pResultPage> {
  const query = new URLSearchParams({ limit: String(page.limit), offset: String(page.offset) })
  return apiRequest(`${h5pPath(activityId)}/results?${query}`, {
    auth: true,
    signal,
    validate: isH5pResultPage,
  })
}

export function exportH5pResultsCsv(activityId: string): Promise<DownloadedFile> {
  return apiDownload(`${h5pPath(activityId)}/export`, { accept: 'text/csv' })
}
