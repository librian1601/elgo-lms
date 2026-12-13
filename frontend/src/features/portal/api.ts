import { apiRequest } from '../../api/client.ts'
import type { ApiRequestOptions } from '../../api/client.ts'
import { ApiError, isEmptyPayload } from '../../api/types.ts'
import { useAuthStore } from '../../core/auth/authStore.ts'
import {
  isPortalAgendaItem,
  isPortalAgendaItemList,
  isPortalAnnouncement,
  isPortalAnnouncementList,
} from './guards.ts'
import type {
  CreatePortalAgendaItemRequest,
  CreatePortalAnnouncementRequest,
  PortalAgendaItem,
  PortalAgendaItemList,
  PortalAnnouncement,
  PortalAnnouncementList,
  UpdatePortalAgendaItemRequest,
  UpdatePortalAnnouncementRequest,
} from './types.ts'

const id = encodeURIComponent

export interface ListPortalAnnouncementsParams {
  readonly limit: number
  readonly offset: number
  readonly includeUnpublished?: boolean
}

export interface ListPortalAgendaParams {
  readonly limit: number
  readonly offset: number
  readonly includeUnpublished?: boolean
  readonly upcoming?: boolean
}

/**
 * Portal reads are public. Only attach a Bearer token when requesting drafts
 * (`includeUnpublished`) or when a session is already active.
 */
function readPortal<T>(
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  options?: { readonly includeUnpublished?: boolean; readonly signal?: AbortSignal },
): Promise<T> {
  const auth =
    options?.includeUnpublished === true || useAuthStore.getState().accessToken !== null
  return apiRequest<T>(path, { auth, signal: options?.signal, validate })
}

function sendAdmin<T>(
  method: 'POST' | 'PATCH',
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  jsonBody: unknown,
): Promise<T> {
  return apiRequest<T>(path, { method, auth: true, jsonBody, validate })
}

async function removeAdmin(path: string): Promise<void> {
  await apiRequest<undefined>(path, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

// Announcements

export function listPortalAnnouncements(
  params: ListPortalAnnouncementsParams,
  signal?: AbortSignal,
): Promise<PortalAnnouncementList> {
  const query = new URLSearchParams({
    limit: String(params.limit),
    offset: String(params.offset),
  })
  if (params.includeUnpublished === true) {
    query.set('include_unpublished', 'true')
  }
  return readPortal(
    `/api/v1/portal/announcements?${query.toString()}`,
    isPortalAnnouncementList,
    { includeUnpublished: params.includeUnpublished, signal },
  )
}

/** Walks admin listing pages to locate one announcement for editing. */
export async function findPortalAnnouncement(
  announcementId: string,
  signal?: AbortSignal,
): Promise<PortalAnnouncement> {
  const limit = 100
  for (let offset = 0; ; offset += limit) {
    const page = await listPortalAnnouncements(
      { limit, offset, includeUnpublished: true },
      signal,
    )
    const found = page.items.find((item) => item.id === announcementId)
    if (found !== undefined) {
      return found
    }
    if (offset + limit >= page.total) {
      throw new ApiError(404, 'not_found', 'Announcement not found')
    }
  }
}

export function createPortalAnnouncement(
  body: CreatePortalAnnouncementRequest,
): Promise<PortalAnnouncement> {
  return sendAdmin('POST', '/api/v1/portal/announcements', isPortalAnnouncement, body)
}

export function updatePortalAnnouncement(
  announcementId: string,
  body: UpdatePortalAnnouncementRequest,
): Promise<PortalAnnouncement> {
  return sendAdmin(
    'PATCH',
    `/api/v1/portal/announcements/${id(announcementId)}`,
    isPortalAnnouncement,
    body,
  )
}

export function deletePortalAnnouncement(announcementId: string): Promise<void> {
  return removeAdmin(`/api/v1/portal/announcements/${id(announcementId)}`)
}

// Academic Agenda

export function listPortalAgendaItems(
  params: ListPortalAgendaParams,
  signal?: AbortSignal,
): Promise<PortalAgendaItemList> {
  const query = new URLSearchParams({
    limit: String(params.limit),
    offset: String(params.offset),
  })
  if (params.includeUnpublished === true) {
    query.set('include_unpublished', 'true')
  }
  if (params.upcoming === true) {
    query.set('upcoming', 'true')
  }
  return readPortal(`/api/v1/portal/agenda?${query.toString()}`, isPortalAgendaItemList, {
    includeUnpublished: params.includeUnpublished,
    signal,
  })
}

/** Walks admin listing pages to locate one agenda item for editing. */
export async function findPortalAgendaItem(
  agendaId: string,
  signal?: AbortSignal,
): Promise<PortalAgendaItem> {
  const limit = 100
  for (let offset = 0; ; offset += limit) {
    const page = await listPortalAgendaItems(
      { limit, offset, includeUnpublished: true },
      signal,
    )
    const found = page.items.find((item) => item.id === agendaId)
    if (found !== undefined) {
      return found
    }
    if (offset + limit >= page.total) {
      throw new ApiError(404, 'not_found', 'Agenda item not found')
    }
  }
}

export function createPortalAgendaItem(
  body: CreatePortalAgendaItemRequest,
): Promise<PortalAgendaItem> {
  return sendAdmin('POST', '/api/v1/portal/agenda', isPortalAgendaItem, body)
}

export function updatePortalAgendaItem(
  agendaId: string,
  body: UpdatePortalAgendaItemRequest,
): Promise<PortalAgendaItem> {
  return sendAdmin(
    'PATCH',
    `/api/v1/portal/agenda/${id(agendaId)}`,
    isPortalAgendaItem,
    body,
  )
}

export function deletePortalAgendaItem(agendaId: string): Promise<void> {
  return removeAdmin(`/api/v1/portal/agenda/${id(agendaId)}`)
}
