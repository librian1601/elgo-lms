import { apiRequest } from '../../../api/client.ts'
import { isHomepageLayout, isHomepageStats, isNullableText, isRecord } from '../guards.ts'
import type { HomepageLayout } from '../types.ts'
import type {
  AdminHomepage,
  HomepageMedia,
  PublishHomepageRequest,
  SaveHomepageDraftRequest,
} from './types.ts'

const HOMEPAGE_PATH = '/api/v1/admin/portal/homepage'

function isNullableLayout(value: unknown): value is HomepageLayout | null {
  return value === null || isHomepageLayout(value)
}

function isAdminHomepage(value: unknown): value is AdminHomepage {
  return (
    isRecord(value) &&
    isNullableLayout(value['draft_layout']) &&
    isNullableLayout(value['published_layout']) &&
    isHomepageLayout(value['default_layout']) &&
    typeof value['has_unpublished_changes'] === 'boolean' &&
    isNullableText(value['draft_updated_at']) &&
    isNullableText(value['published_at']) &&
    typeof value['version'] === 'number' &&
    isHomepageStats(value['stats'])
  )
}

function isHomepageMedia(value: unknown): value is HomepageMedia {
  return isRecord(value) && typeof value['media_url'] === 'string'
}

export function getAdminHomepage(signal?: AbortSignal): Promise<AdminHomepage> {
  return apiRequest(HOMEPAGE_PATH, { auth: true, signal, validate: isAdminHomepage })
}

export function saveHomepageDraft(input: SaveHomepageDraftRequest): Promise<AdminHomepage> {
  return apiRequest(`${HOMEPAGE_PATH}/draft`, {
    method: 'PUT',
    auth: true,
    jsonBody: input,
    validate: isAdminHomepage,
  })
}

export function publishHomepage(input: PublishHomepageRequest): Promise<AdminHomepage> {
  return apiRequest(`${HOMEPAGE_PATH}/publish`, {
    method: 'POST',
    auth: true,
    jsonBody: input,
    validate: isAdminHomepage,
  })
}

export function resetHomepage(): Promise<AdminHomepage> {
  return apiRequest(`${HOMEPAGE_PATH}/reset`, {
    method: 'POST',
    auth: true,
    validate: isAdminHomepage,
  })
}

export function uploadHomepageMedia(file: File): Promise<HomepageMedia> {
  const body = new FormData()
  body.set('file', file)
  return apiRequest(`${HOMEPAGE_PATH}/media`, {
    method: 'POST',
    auth: true,
    body,
    validate: isHomepageMedia,
  })
}
