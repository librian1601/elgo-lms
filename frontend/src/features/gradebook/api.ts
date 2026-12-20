import { apiDownload, apiRequest } from '../../api/client.ts'
import { pathWithGroupId } from '../courses/groups/utils.ts'
import type { ApiRequestOptions, DownloadedFile } from '../../api/client.ts'
import { isEmptyPayload } from '../../api/types.ts'
import {
  isGradebookMatrix,
  isGradeCategory,
  isGradeEntry,
  isGradeItem,
  isStudentGradebook,
} from './guards.ts'
import type {
  CreateGradeCategoryRequest,
  CreateGradeItemRequest,
  GradebookMatrix,
  GradeCategory,
  GradeEntry,
  GradeItem,
  SetGradeEntryRequest,
  StudentGradebook,
  UpdateGradeCategoryRequest,
  UpdateGradeItemRequest,
} from './types.ts'

const id = encodeURIComponent

const coursePath = (courseId: string): string => `/api/v1/courses/${id(courseId)}`
const categoryPath = (categoryId: string): string => `/api/v1/grade-categories/${id(categoryId)}`
const itemPath = (itemId: string): string => `/api/v1/grade-items/${id(itemId)}`

function read<T>(
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  signal?: AbortSignal,
): Promise<T> {
  return apiRequest<T>(path, { auth: true, signal, validate })
}

function send<T>(
  method: 'POST' | 'PUT' | 'PATCH',
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  json: unknown,
): Promise<T> {
  return apiRequest<T>(path, { method, auth: true, validate, jsonBody: json })
}

async function remove(path: string): Promise<void> {
  await apiRequest<undefined>(path, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export function getGradebook(
  courseId: string,
  signal?: AbortSignal,
  groupId?: string,
): Promise<GradebookMatrix> {
  return read(pathWithGroupId(`${coursePath(courseId)}/gradebook`, groupId), isGradebookMatrix, signal)
}

export function getMyGradebook(courseId: string, signal?: AbortSignal): Promise<StudentGradebook> {
  return read(`${coursePath(courseId)}/gradebook/me`, isStudentGradebook, signal)
}

export function exportGradebook(courseId: string, groupId?: string): Promise<DownloadedFile> {
  return apiDownload(pathWithGroupId(`${coursePath(courseId)}/gradebook/export.csv`, groupId), {
    accept: 'text/csv',
  })
}

export function createCategory(
  courseId: string,
  body: CreateGradeCategoryRequest,
): Promise<GradeCategory> {
  return send('POST', `${coursePath(courseId)}/grade-categories`, isGradeCategory, body)
}

export function updateCategory(
  categoryId: string,
  body: UpdateGradeCategoryRequest,
): Promise<GradeCategory> {
  return send('PATCH', categoryPath(categoryId), isGradeCategory, body)
}

export function deleteCategory(categoryId: string): Promise<void> {
  return remove(categoryPath(categoryId))
}

export function createItem(courseId: string, body: CreateGradeItemRequest): Promise<GradeItem> {
  return send('POST', `${coursePath(courseId)}/grade-items`, isGradeItem, body)
}

export function updateItem(itemId: string, body: UpdateGradeItemRequest): Promise<GradeItem> {
  return send('PATCH', itemPath(itemId), isGradeItem, body)
}

export function deleteItem(itemId: string): Promise<void> {
  return remove(itemPath(itemId))
}

export function setEntry(
  itemId: string,
  userId: string,
  body: SetGradeEntryRequest,
): Promise<GradeEntry> {
  return send('PUT', `${itemPath(itemId)}/entries/${id(userId)}`, isGradeEntry, body)
}
