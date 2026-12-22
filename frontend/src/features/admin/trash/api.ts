import { apiRequest } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import { isBackgroundJob } from '../../completion/guards.ts'
import type { BackgroundJob } from '../../completion/types.ts'
import { isEmptyTrashResult, isTrashList, isTrashPurgeResult, isTrashSettings } from './guards.ts'
import { trashQueryString } from './trashLogic.ts'
import type { TrashQuery } from './trashLogic.ts'
import type {
  EmptyTrashRequest,
  EmptyTrashResult,
  TrashEntityType,
  TrashList,
  TrashPurgeResult,
  TrashSettings,
} from './types.ts'

const TRASH_PATH = '/api/v1/admin/trash'

function itemPath(entityType: TrashEntityType, id: string): string {
  return `${TRASH_PATH}/${encodeURIComponent(entityType)}/${encodeURIComponent(id)}`
}

export function listTrash(query: TrashQuery, signal?: AbortSignal): Promise<TrashList> {
  return apiRequest<TrashList>(`${TRASH_PATH}?${trashQueryString(query)}`, {
    auth: true,
    signal,
    validate: isTrashList,
  })
}

export async function restoreTrashItem(entityType: TrashEntityType, id: string): Promise<void> {
  await apiRequest<undefined>(`${itemPath(entityType, id)}/restore`, {
    method: 'POST',
    auth: true,
    validate: isEmptyPayload,
  })
}

export function purgeTrashItem(entityType: TrashEntityType, id: string): Promise<TrashPurgeResult> {
  return apiRequest<TrashPurgeResult>(itemPath(entityType, id), {
    method: 'DELETE',
    auth: true,
    validate: isTrashPurgeResult,
  })
}

export function emptyTrash(body: EmptyTrashRequest): Promise<EmptyTrashResult> {
  return apiRequest<EmptyTrashResult>(`${TRASH_PATH}/empty`, {
    method: 'POST',
    auth: true,
    jsonBody: body,
    validate: isEmptyTrashResult,
  })
}

export function getTrashSettings(signal?: AbortSignal): Promise<TrashSettings> {
  return apiRequest<TrashSettings>(`${TRASH_PATH}/settings`, {
    auth: true,
    signal,
    validate: isTrashSettings,
  })
}

export function updateTrashSettings(retentionDays: number): Promise<TrashSettings> {
  return apiRequest<TrashSettings>(`${TRASH_PATH}/settings`, {
    method: 'PUT',
    auth: true,
    jsonBody: { retention_days: retentionDays },
    validate: isTrashSettings,
  })
}

/** Queues an orphan storage cleanup, or returns the one already queued or running. */
export function startStorageCleanup(): Promise<BackgroundJob> {
  return apiRequest<BackgroundJob>('/api/v1/admin/storage/cleanup', {
    method: 'POST',
    auth: true,
    validate: isBackgroundJob,
  })
}
