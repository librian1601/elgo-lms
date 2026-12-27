import { apiRequest } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import {
  isWiki,
  isWikiPage,
  isWikiPageVersionDetail,
  isWikiPageVersionList,
} from './guards.ts'
import type {
  CreateWikiPageRequest,
  CreateWikiRequest,
  RevertWikiPageRequest,
  SetWikiPageLockRequest,
  UpdateWikiPageRequest,
  UpdateWikiRequest,
  Wiki,
  WikiPage,
  WikiPageVersionDetail,
  WikiPageVersionList,
} from './types.ts'

const wikiPath = (activityId: string) => `/api/v1/wikis/${encodeURIComponent(activityId)}`
const pagePath = (activityId: string, pageId: string) =>
  `${wikiPath(activityId)}/pages/${encodeURIComponent(pageId)}`

export function createWiki(
  courseId: string,
  sectionId: string,
  jsonBody: CreateWikiRequest,
): Promise<Wiki> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/wikis`,
    { method: 'POST', auth: true, jsonBody, validate: isWiki },
  )
}

export function getWiki(activityId: string, signal?: AbortSignal): Promise<Wiki> {
  return apiRequest(wikiPath(activityId), { auth: true, signal, validate: isWiki })
}

export function updateWiki(activityId: string, jsonBody: UpdateWikiRequest): Promise<Wiki> {
  return apiRequest(wikiPath(activityId), {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isWiki,
  })
}

export function createWikiPage(
  activityId: string,
  jsonBody: CreateWikiPageRequest,
): Promise<WikiPage> {
  return apiRequest(`${wikiPath(activityId)}/pages`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isWikiPage,
  })
}

export function getWikiPage(
  activityId: string,
  pageId: string,
  signal?: AbortSignal,
): Promise<WikiPage> {
  return apiRequest(pagePath(activityId, pageId), { auth: true, signal, validate: isWikiPage })
}

export function updateWikiPage(
  activityId: string,
  pageId: string,
  jsonBody: UpdateWikiPageRequest,
): Promise<WikiPage> {
  return apiRequest(pagePath(activityId, pageId), {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isWikiPage,
  })
}

export function setWikiPageLock(
  activityId: string,
  pageId: string,
  jsonBody: SetWikiPageLockRequest,
): Promise<WikiPage> {
  return apiRequest(`${pagePath(activityId, pageId)}/lock`, {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isWikiPage,
  })
}

export async function deleteWikiPage(activityId: string, pageId: string): Promise<void> {
  await apiRequest<undefined>(pagePath(activityId, pageId), {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export function listWikiPageVersions(
  activityId: string,
  pageId: string,
  signal?: AbortSignal,
): Promise<WikiPageVersionList> {
  return apiRequest(`${pagePath(activityId, pageId)}/versions`, {
    auth: true,
    signal,
    validate: isWikiPageVersionList,
  })
}

export function getWikiPageVersion(
  activityId: string,
  pageId: string,
  versionNumber: number,
  signal?: AbortSignal,
): Promise<WikiPageVersionDetail> {
  return apiRequest(`${pagePath(activityId, pageId)}/versions/${encodeURIComponent(String(versionNumber))}`, {
    auth: true,
    signal,
    validate: isWikiPageVersionDetail,
  })
}

export function revertWikiPageVersion(
  activityId: string,
  pageId: string,
  versionNumber: number,
  jsonBody?: RevertWikiPageRequest,
): Promise<WikiPage> {
  return apiRequest(
    `${pagePath(activityId, pageId)}/versions/${encodeURIComponent(String(versionNumber))}/revert`,
    {
      method: 'POST',
      auth: true,
      ...(jsonBody !== undefined ? { jsonBody } : {}),
      validate: isWikiPage,
    },
  )
}
