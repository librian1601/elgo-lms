import { apiRequest } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import {
  isStickyNote,
  isStickyNoteColumn,
  isStickyNoteColumnList,
  isStickyNotesBoard,
  isStickyNoteVoteResult,
} from './guards.ts'
import type {
  CreateStickyNoteColumnRequest,
  CreateStickyNoteRequest,
  CreateStickyNotesRequest,
  ReorderStickyNoteColumnsRequest,
  StickyNote,
  StickyNoteColumn,
  StickyNoteColumnList,
  StickyNotesBoard,
  StickyNoteVoteResult,
  UpdateStickyNoteColumnRequest,
  UpdateStickyNoteRequest,
  UpdateStickyNotesRequest,
} from './types.ts'

const boardPath = (activityId: string) => `/api/v1/sticky-notes/${encodeURIComponent(activityId)}`

async function sendDelete(path: string): Promise<void> {
  await apiRequest<undefined>(path, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export function createStickyNotes(
  courseId: string,
  sectionId: string,
  jsonBody: CreateStickyNotesRequest,
): Promise<StickyNotesBoard> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/sticky-notes`,
    { method: 'POST', auth: true, jsonBody, validate: isStickyNotesBoard },
  )
}

export function getStickyNotes(
  activityId: string,
  signal?: AbortSignal,
): Promise<StickyNotesBoard> {
  return apiRequest(boardPath(activityId), { auth: true, signal, validate: isStickyNotesBoard })
}

export function updateStickyNotes(
  activityId: string,
  jsonBody: UpdateStickyNotesRequest,
): Promise<StickyNotesBoard> {
  return apiRequest(boardPath(activityId), {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isStickyNotesBoard,
  })
}

export function createStickyNoteColumn(
  activityId: string,
  jsonBody: CreateStickyNoteColumnRequest,
): Promise<StickyNoteColumn> {
  return apiRequest(`${boardPath(activityId)}/columns`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isStickyNoteColumn,
  })
}

export function updateStickyNoteColumn(
  activityId: string,
  columnId: string,
  jsonBody: UpdateStickyNoteColumnRequest,
): Promise<StickyNoteColumn> {
  return apiRequest(`${boardPath(activityId)}/columns/${encodeURIComponent(columnId)}`, {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isStickyNoteColumn,
  })
}

export function deleteStickyNoteColumn(activityId: string, columnId: string): Promise<void> {
  return sendDelete(`${boardPath(activityId)}/columns/${encodeURIComponent(columnId)}`)
}

export function reorderStickyNoteColumns(
  activityId: string,
  jsonBody: ReorderStickyNoteColumnsRequest,
): Promise<StickyNoteColumnList> {
  return apiRequest(`${boardPath(activityId)}/columns/reorder`, {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isStickyNoteColumnList,
  })
}

export function createStickyNote(
  activityId: string,
  jsonBody: CreateStickyNoteRequest,
): Promise<StickyNote> {
  return apiRequest(`${boardPath(activityId)}/notes`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isStickyNote,
  })
}

export function updateStickyNote(
  activityId: string,
  noteId: string,
  jsonBody: UpdateStickyNoteRequest,
): Promise<StickyNote> {
  return apiRequest(`${boardPath(activityId)}/notes/${encodeURIComponent(noteId)}`, {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isStickyNote,
  })
}

export function deleteStickyNote(activityId: string, noteId: string): Promise<void> {
  return sendDelete(`${boardPath(activityId)}/notes/${encodeURIComponent(noteId)}`)
}

export function toggleStickyNoteVote(
  activityId: string,
  noteId: string,
): Promise<StickyNoteVoteResult> {
  return apiRequest(`${boardPath(activityId)}/notes/${encodeURIComponent(noteId)}/vote`, {
    method: 'POST',
    auth: true,
    validate: isStickyNoteVoteResult,
  })
}
