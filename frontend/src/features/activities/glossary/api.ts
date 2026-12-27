import { apiRequest } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import { glossarySearchQuery, isGlossary, isGlossaryEntry, isGlossaryEntryPage } from './guards.ts'
import type {
  CreateGlossaryRequest,
  Glossary,
  GlossaryEntry,
  GlossaryEntryInput,
  GlossaryEntryPage,
  GlossarySearch,
  UpdateGlossaryRequest,
} from './types.ts'

const glossaryPath = (activityId: string) => `/api/v1/glossaries/${encodeURIComponent(activityId)}`
const entryPath = (activityId: string, entryId: string) =>
  `${glossaryPath(activityId)}/entries/${encodeURIComponent(entryId)}`

async function sendForNothing(method: 'POST' | 'DELETE', path: string): Promise<void> {
  await apiRequest<undefined>(path, {
    method,
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export function createGlossary(
  courseId: string,
  sectionId: string,
  jsonBody: CreateGlossaryRequest,
): Promise<Glossary> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/glossaries`,
    { method: 'POST', auth: true, jsonBody, validate: isGlossary },
  )
}

export function getGlossary(activityId: string, signal?: AbortSignal): Promise<Glossary> {
  return apiRequest(glossaryPath(activityId), { auth: true, signal, validate: isGlossary })
}

export function updateGlossary(
  activityId: string,
  jsonBody: UpdateGlossaryRequest,
): Promise<Glossary> {
  return apiRequest(glossaryPath(activityId), {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isGlossary,
  })
}

export function listGlossaryEntries(
  activityId: string,
  search: GlossarySearch,
  signal?: AbortSignal,
): Promise<GlossaryEntryPage> {
  return apiRequest(`${glossaryPath(activityId)}/entries?${glossarySearchQuery(search)}`, {
    auth: true,
    signal,
    validate: isGlossaryEntryPage,
  })
}

export function getGlossaryEntry(
  activityId: string,
  entryId: string,
  signal?: AbortSignal,
): Promise<GlossaryEntry> {
  return apiRequest(entryPath(activityId, entryId), {
    auth: true,
    signal,
    validate: isGlossaryEntry,
  })
}

export function createGlossaryEntry(
  activityId: string,
  jsonBody: GlossaryEntryInput,
): Promise<GlossaryEntry> {
  return apiRequest(`${glossaryPath(activityId)}/entries`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isGlossaryEntry,
  })
}

export function updateGlossaryEntry(
  activityId: string,
  entryId: string,
  jsonBody: GlossaryEntryInput,
): Promise<GlossaryEntry> {
  return apiRequest(entryPath(activityId, entryId), {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isGlossaryEntry,
  })
}

export function deleteGlossaryEntry(activityId: string, entryId: string): Promise<void> {
  return sendForNothing('DELETE', entryPath(activityId, entryId))
}

export function approveGlossaryEntry(activityId: string, entryId: string): Promise<GlossaryEntry> {
  return apiRequest(`${entryPath(activityId, entryId)}/approve`, {
    method: 'POST',
    auth: true,
    validate: isGlossaryEntry,
  })
}

/** Rejecting removes the pending entry. */
export function rejectGlossaryEntry(activityId: string, entryId: string): Promise<void> {
  return sendForNothing('POST', `${entryPath(activityId, entryId)}/reject`)
}
