import type {
  PortalAgendaItem,
  PortalAgendaItemList,
  PortalAnnouncement,
  PortalAnnouncementList,
} from './types.ts'

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isOptionalString(value: unknown): boolean {
  return value === undefined || typeof value === 'string'
}

export function isPortalAnnouncement(value: unknown): value is PortalAnnouncement {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['body_html'] === 'string' &&
    typeof value['published'] === 'boolean' &&
    typeof value['pinned'] === 'boolean' &&
    isOptionalString(value['published_at']) &&
    typeof value['created_at'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}

export function isPortalAnnouncementList(value: unknown): value is PortalAnnouncementList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isPortalAnnouncement) &&
    typeof value['total'] === 'number' &&
    typeof value['limit'] === 'number' &&
    typeof value['offset'] === 'number'
  )
}

export function isPortalAgendaItem(value: unknown): value is PortalAgendaItem {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['description'] === 'string' &&
    typeof value['starts_at'] === 'string' &&
    isOptionalString(value['ends_at']) &&
    typeof value['location'] === 'string' &&
    typeof value['published'] === 'boolean' &&
    typeof value['created_at'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}

export function isPortalAgendaItemList(value: unknown): value is PortalAgendaItemList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isPortalAgendaItem) &&
    typeof value['total'] === 'number' &&
    typeof value['limit'] === 'number' &&
    typeof value['offset'] === 'number'
  )
}
