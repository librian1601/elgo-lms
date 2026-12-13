import { isRichHtmlBlank } from '../../activities/forum/threadTree.ts'
import {
  dateTimePartsFromDate,
  dateTimePartsFromIso,
  isoFromDateTimeParts,
} from '../../courses/utils/courseDraft.ts'
import type { DateTimeParts } from '../../courses/utils/courseDraft.ts'
import type {
  CreatePortalAgendaItemRequest,
  CreatePortalAnnouncementRequest,
  PortalAgendaItem,
  PortalAnnouncement,
  UpdatePortalAgendaItemRequest,
  UpdatePortalAnnouncementRequest,
} from '../types.ts'

// ---- Portal Announcement Draft ----

export interface AnnouncementDraft {
  readonly title: string
  readonly bodyHtml: string
  readonly published: boolean
  readonly pinned: boolean
}

export const EMPTY_ANNOUNCEMENT_DRAFT: AnnouncementDraft = {
  title: '',
  bodyHtml: '',
  published: true,
  pinned: false,
}

export function draftFromAnnouncement(item: PortalAnnouncement): AnnouncementDraft {
  return {
    title: item.title,
    bodyHtml: item.body_html,
    published: item.published,
    pinned: item.pinned,
  }
}

export function isAnnouncementDraftDirty(
  draft: AnnouncementDraft,
  initial: AnnouncementDraft,
): boolean {
  return (
    draft.title !== initial.title ||
    draft.bodyHtml !== initial.bodyHtml ||
    draft.published !== initial.published ||
    draft.pinned !== initial.pinned
  )
}

export type AnnouncementDraftErrorField = 'title' | 'body_html'
export type AnnouncementDraftErrorKey = 'title_required' | 'body_required'

export function validateAnnouncementDraft(
  draft: AnnouncementDraft,
): Readonly<Partial<Record<AnnouncementDraftErrorField, AnnouncementDraftErrorKey>>> {
  const errors: Partial<Record<AnnouncementDraftErrorField, AnnouncementDraftErrorKey>> = {}
  if (draft.title.trim() === '') {
    errors.title = 'title_required'
  }
  if (isRichHtmlBlank(draft.bodyHtml)) {
    errors.body_html = 'body_required'
  }
  return errors
}

export function buildCreateAnnouncementRequest(
  draft: AnnouncementDraft,
): CreatePortalAnnouncementRequest {
  return {
    title: draft.title.trim(),
    body_html: draft.bodyHtml,
    published: draft.published,
    pinned: draft.pinned,
  }
}

export function buildUpdateAnnouncementRequest(
  draft: AnnouncementDraft,
  original: PortalAnnouncement,
): UpdatePortalAnnouncementRequest {
  const body: UpdatePortalAnnouncementRequest = {}
  const title = draft.title.trim()
  if (title !== original.title) {
    body.title = title
  }
  if (draft.bodyHtml !== original.body_html) {
    body.body_html = draft.bodyHtml
  }
  if (draft.published !== original.published) {
    body.published = draft.published
  }
  if (draft.pinned !== original.pinned) {
    body.pinned = draft.pinned
  }
  return body
}

// ---- Portal Agenda Draft ----

export interface AgendaDraft {
  readonly title: string
  readonly description: string
  readonly startsAt: DateTimeParts
  readonly endsAtEnabled: boolean
  readonly endsAt: DateTimeParts
  readonly location: string
  readonly published: boolean
}

export function createInitialAgendaDraft(now: Date = new Date()): AgendaDraft {
  const start = new Date(now.getFullYear(), now.getMonth(), now.getDate(), 9, 0, 0, 0)
  const end = new Date(now.getFullYear(), now.getMonth(), now.getDate(), 11, 0, 0, 0)
  return {
    title: '',
    description: '',
    startsAt: dateTimePartsFromDate(start),
    endsAtEnabled: false,
    endsAt: dateTimePartsFromDate(end),
    location: '',
    published: true,
  }
}

export function draftFromAgendaItem(
  item: PortalAgendaItem,
  now: Date = new Date(),
): AgendaDraft {
  const startsAt = dateTimePartsFromIso(item.starts_at)
  const hasEnd = item.ends_at !== undefined && item.ends_at !== ''
  const fallbackEnd = new Date(
    Date.parse(item.starts_at) || now.getTime(),
  )
  fallbackEnd.setHours(fallbackEnd.getHours() + 2)
  return {
    title: item.title,
    description: item.description,
    startsAt,
    endsAtEnabled: hasEnd,
    endsAt: hasEnd ? dateTimePartsFromIso(item.ends_at) : dateTimePartsFromDate(fallbackEnd),
    location: item.location,
    published: item.published,
  }
}

function sameDateTime(a: DateTimeParts, b: DateTimeParts): boolean {
  return a.date === b.date && a.hour === b.hour && a.minute === b.minute
}

export function isAgendaDraftDirty(draft: AgendaDraft, initial: AgendaDraft): boolean {
  return (
    draft.title !== initial.title ||
    draft.description !== initial.description ||
    !sameDateTime(draft.startsAt, initial.startsAt) ||
    draft.endsAtEnabled !== initial.endsAtEnabled ||
    (draft.endsAtEnabled && !sameDateTime(draft.endsAt, initial.endsAt)) ||
    draft.location !== initial.location ||
    draft.published !== initial.published
  )
}

export type AgendaDraftErrorField = 'title' | 'starts_at' | 'ends_at'
export type AgendaDraftErrorKey =
  | 'title_required'
  | 'starts_at_required'
  | 'ends_at_required'
  | 'ends_at_before_start'

export function validateAgendaDraft(
  draft: AgendaDraft,
): Readonly<Partial<Record<AgendaDraftErrorField, AgendaDraftErrorKey>>> {
  const errors: Partial<Record<AgendaDraftErrorField, AgendaDraftErrorKey>> = {}
  if (draft.title.trim() === '') {
    errors.title = 'title_required'
  }
  const startIso = isoFromDateTimeParts(draft.startsAt)
  if (startIso === null) {
    errors.starts_at = 'starts_at_required'
  }
  if (draft.endsAtEnabled) {
    const endIso = isoFromDateTimeParts(draft.endsAt)
    if (endIso === null) {
      errors.ends_at = 'ends_at_required'
    } else if (startIso !== null && Date.parse(endIso) < Date.parse(startIso)) {
      errors.ends_at = 'ends_at_before_start'
    }
  }
  return errors
}

export function buildCreateAgendaRequest(draft: AgendaDraft): CreatePortalAgendaItemRequest {
  const startIso = isoFromDateTimeParts(draft.startsAt) ?? new Date().toISOString()
  const endIso = draft.endsAtEnabled ? isoFromDateTimeParts(draft.endsAt) : null
  const description = draft.description.trim()
  const location = draft.location.trim()
  return {
    title: draft.title.trim(),
    ...(description !== '' ? { description } : {}),
    starts_at: startIso,
    ...(endIso !== null ? { ends_at: endIso } : {}),
    ...(location !== '' ? { location } : {}),
    published: draft.published,
  }
}

function sameIsoTimestamp(a: string | null, b: string | undefined): boolean {
  if (a === null) {
    return b === undefined || b === ''
  }
  if (b === undefined || b === '') {
    return false
  }
  return Date.parse(a) === Date.parse(b)
}

export function buildUpdateAgendaRequest(
  draft: AgendaDraft,
  original: PortalAgendaItem,
): UpdatePortalAgendaItemRequest {
  const body: UpdatePortalAgendaItemRequest = {}
  const title = draft.title.trim()
  const description = draft.description.trim()
  const location = draft.location.trim()
  const nextStartIso = isoFromDateTimeParts(draft.startsAt)
  const nextEndIso = draft.endsAtEnabled ? isoFromDateTimeParts(draft.endsAt) : null

  if (title !== original.title) {
    body.title = title
  }
  if (description !== original.description) {
    body.description = description
  }
  if (location !== original.location) {
    body.location = location
  }
  if (nextStartIso !== null && !sameIsoTimestamp(nextStartIso, original.starts_at)) {
    body.starts_at = nextStartIso
  }
  if (!sameIsoTimestamp(nextEndIso, original.ends_at)) {
    body.ends_at = nextEndIso
  }
  if (draft.published !== original.published) {
    body.published = draft.published
  }
  return body
}

// ---- Calendar & Schedule Helpers ----

function pad2(value: number): string {
  return String(value).padStart(2, '0')
}

export function localDateKeyOf(date: Date): string {
  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}`
}

const MAX_CALENDAR_SPAN_DAYS = 31

/**
 * Indexes agenda items by local calendar day (`YYYY-MM-DD`) so the Mini
 * Academic Calendar can highlight every day covered by an event.
 */
export function groupAgendaByLocalDate(
  items: readonly PortalAgendaItem[],
): ReadonlyMap<string, readonly PortalAgendaItem[]> {
  const grouped = new Map<string, PortalAgendaItem[]>()

  for (const item of items) {
    const start = new Date(item.starts_at)
    if (Number.isNaN(start.getTime())) {
      continue
    }
    const endRaw = item.ends_at !== undefined ? new Date(item.ends_at) : start
    const end = Number.isNaN(endRaw.getTime()) || endRaw.getTime() < start.getTime() ? start : endRaw

    const cursor = new Date(start.getFullYear(), start.getMonth(), start.getDate())
    const lastDay = new Date(end.getFullYear(), end.getMonth(), end.getDate())

    for (let step = 0; step < MAX_CALENDAR_SPAN_DAYS && cursor <= lastDay; step += 1) {
      const key = localDateKeyOf(cursor)
      const list = grouped.get(key)
      if (list === undefined) {
        grouped.set(key, [item])
      } else {
        list.push(item)
      }
      cursor.setDate(cursor.getDate() + 1)
    }
  }

  return grouped
}

/** Reports whether an agenda item is happening at `nowMs`. */
export function isAgendaOngoing(item: Pick<PortalAgendaItem, 'starts_at' | 'ends_at'>, nowMs: number): boolean {
  const startMs = Date.parse(item.starts_at)
  if (Number.isNaN(startMs) || nowMs < startMs) {
    return false
  }
  if (item.ends_at === undefined) {
    // Without an end time, treat as ongoing during the same local day.
    const start = new Date(startMs)
    const now = new Date(nowMs)
    return localDateKeyOf(start) === localDateKeyOf(now)
  }
  const endMs = Date.parse(item.ends_at)
  return !Number.isNaN(endMs) && nowMs <= endMs
}
