import { apiDownload, apiRequest } from '../../../api/client.ts'
import type { DownloadedFile } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import {
  isDatabaseDetail,
  isDatabaseEntry,
  isDatabaseEntryDetail,
  isDatabaseEntryPage,
  isDatabaseField,
  isDatabaseFieldList,
} from './guards.ts'
import type {
  CreateDatabaseRequest,
  DatabaseDetail,
  DatabaseEntry,
  DatabaseEntryDetail,
  DatabaseEntryPage,
  DatabaseEntryPayload,
  DatabaseEntrySort,
  DatabaseEntryStatusFilter,
  DatabaseField,
  DatabaseFieldInput,
  DatabaseFieldList,
  DatabaseSortDirection,
  UpdateDatabaseRequest,
} from './types.ts'

const dbPath = (activityId: string) => `/api/v1/databases/${encodeURIComponent(activityId)}`

export function createDatabase(
  courseId: string,
  sectionId: string,
  jsonBody: CreateDatabaseRequest,
): Promise<DatabaseDetail> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/databases`,
    { method: 'POST', auth: true, jsonBody, validate: isDatabaseDetail },
  )
}

export function getDatabase(activityId: string, signal?: AbortSignal): Promise<DatabaseDetail> {
  return apiRequest(dbPath(activityId), {
    auth: true,
    signal,
    validate: isDatabaseDetail,
  })
}

export function updateDatabase(
  activityId: string,
  jsonBody: UpdateDatabaseRequest,
): Promise<DatabaseDetail> {
  return apiRequest(dbPath(activityId), {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isDatabaseDetail,
  })
}

export function createDatabaseField(
  activityId: string,
  jsonBody: DatabaseFieldInput,
): Promise<DatabaseField> {
  return apiRequest(`${dbPath(activityId)}/fields`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isDatabaseField,
  })
}

export function updateDatabaseField(
  activityId: string,
  fieldId: string,
  jsonBody: DatabaseFieldInput,
): Promise<DatabaseField> {
  return apiRequest(`${dbPath(activityId)}/fields/${encodeURIComponent(fieldId)}`, {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isDatabaseField,
  })
}

export function deleteDatabaseField(activityId: string, fieldId: string): Promise<void> {
  return apiRequest(`${dbPath(activityId)}/fields/${encodeURIComponent(fieldId)}`, {
    method: 'DELETE',
    auth: true,
    validate: isEmptyPayload,
  }).then(() => undefined)
}

export function reorderDatabaseFields(
  activityId: string,
  fieldIds: readonly string[],
): Promise<DatabaseFieldList> {
  return apiRequest(`${dbPath(activityId)}/fields/order`, {
    method: 'PUT',
    auth: true,
    jsonBody: { field_ids: [...fieldIds] },
    validate: isDatabaseFieldList,
  })
}

export interface DatabaseEntriesSearch {
  readonly q?: string
  readonly status?: DatabaseEntryStatusFilter
  readonly filterFieldId?: string
  readonly filterValue?: string
  readonly sort?: DatabaseEntrySort
  readonly sortFieldId?: string
  readonly sortDir?: DatabaseSortDirection
  readonly limit?: number
  readonly offset?: number
}

export function listDatabaseEntries(
  activityId: string,
  search: DatabaseEntriesSearch,
  signal?: AbortSignal,
): Promise<DatabaseEntryPage> {
  const params = new URLSearchParams()
  if (search.q !== undefined && search.q.trim() !== '') {
    params.set('q', search.q.trim())
  }
  if (search.status !== undefined && search.status !== 'all') {
    params.set('status', search.status)
  }
  if (
    search.filterFieldId !== undefined &&
    search.filterFieldId !== '' &&
    search.filterValue !== undefined &&
    search.filterValue !== ''
  ) {
    params.set('filter_field_id', search.filterFieldId)
    params.set('filter_value', search.filterValue)
  }
  if (search.sort !== undefined) {
    params.set('sort', search.sort)
  }
  if (search.sort === 'field' && search.sortFieldId !== undefined && search.sortFieldId !== '') {
    params.set('sort_field_id', search.sortFieldId)
    if (search.sortDir !== undefined) {
      params.set('sort_dir', search.sortDir)
    }
  }
  if (search.limit !== undefined) {
    params.set('limit', String(search.limit))
  }
  if (search.offset !== undefined && search.offset > 0) {
    params.set('offset', String(search.offset))
  }
  const qs = params.toString()
  return apiRequest(`${dbPath(activityId)}/entries${qs !== '' ? `?${qs}` : ''}`, {
    auth: true,
    signal,
    validate: isDatabaseEntryPage,
  })
}

export function getDatabaseEntry(
  activityId: string,
  entryId: string,
  signal?: AbortSignal,
): Promise<DatabaseEntryDetail> {
  return apiRequest(`${dbPath(activityId)}/entries/${encodeURIComponent(entryId)}`, {
    auth: true,
    signal,
    validate: isDatabaseEntryDetail,
  })
}

export interface SaveDatabaseEntryInput {
  readonly payload: DatabaseEntryPayload
  readonly files: Readonly<Record<string, File>>
}

function buildEntryFormData(input: SaveDatabaseEntryInput): FormData {
  const form = new FormData()
  form.append('payload', JSON.stringify(input.payload))
  for (const [fieldId, file] of Object.entries(input.files)) {
    form.append(`file_${fieldId}`, file)
  }
  return form
}

export function createDatabaseEntry(
  activityId: string,
  input: SaveDatabaseEntryInput,
): Promise<DatabaseEntry> {
  return apiRequest(`${dbPath(activityId)}/entries`, {
    method: 'POST',
    auth: true,
    body: buildEntryFormData(input),
    validate: isDatabaseEntry,
  })
}

export function updateDatabaseEntry(
  activityId: string,
  entryId: string,
  input: SaveDatabaseEntryInput,
): Promise<DatabaseEntry> {
  return apiRequest(`${dbPath(activityId)}/entries/${encodeURIComponent(entryId)}`, {
    method: 'PUT',
    auth: true,
    body: buildEntryFormData(input),
    validate: isDatabaseEntry,
  })
}

export function deleteDatabaseEntry(activityId: string, entryId: string): Promise<void> {
  return apiRequest(`${dbPath(activityId)}/entries/${encodeURIComponent(entryId)}`, {
    method: 'DELETE',
    auth: true,
    validate: isEmptyPayload,
  }).then(() => undefined)
}

export function approveDatabaseEntry(activityId: string, entryId: string): Promise<DatabaseEntry> {
  return apiRequest(`${dbPath(activityId)}/entries/${encodeURIComponent(entryId)}/approve`, {
    method: 'POST',
    auth: true,
    validate: isDatabaseEntry,
  })
}

export function exportDatabaseEntriesCsv(activityId: string): Promise<DownloadedFile> {
  return apiDownload(`${dbPath(activityId)}/entries/export`, { accept: 'text/csv' })
}
