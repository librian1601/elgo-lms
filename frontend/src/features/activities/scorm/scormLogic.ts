import { isRecord } from '../../../api/types.ts'
import type { SiteLocale } from '../../../api/types.ts'
import { parseDecimal } from '../utils/format.ts'
import type {
  ScormAttempt,
  ScormDetail,
  ScormItem,
  ScormLaunch,
  ScormScoState,
  ScormValues,
} from './types.ts'

// ---- messages of the runtime ----

export interface RuntimeMessage {
  /** The same message may arrive twice when content turns its page. */
  readonly id: string
  readonly type: 'commit' | 'terminate' | 'ended'
  readonly values: ScormValues
}

export interface FrameMessage {
  readonly source: unknown
  readonly origin: string
  readonly data: unknown
}

function isValues(value: unknown): value is ScormValues {
  return isRecord(value) && Object.values(value).every((item) => typeof item === 'string')
}

/**
 * Reads a message as one of the SCORM runtime, or null. Any page may post to
 * this window: only the frame of the player counts, which has no origin in its
 * sandbox, with the nonce of this launch. The values are the content's word;
 * the server checks each of them again.
 */
export function readRuntimeMessage(
  event: FrameMessage,
  frame: unknown,
  launch: Pick<ScormLaunch, 'nonce' | 'sco_id'>,
): RuntimeMessage | null {
  if (frame === null || frame === undefined || event.source !== frame || event.origin !== 'null') {
    return null
  }
  const { data } = event
  if (!isRecord(data) || data['nonce'] !== launch.nonce || data['sco_id'] !== launch.sco_id) {
    return null
  }
  const { id, type, values } = data
  if (typeof id !== 'string' || id === '' || !isValues(values)) {
    return null
  }
  return type === 'commit' || type === 'terminate' || type === 'ended' ? { id, type, values } : null
}

// ---- items ----

export interface ScormRow {
  readonly id: string
  readonly title: string
  readonly launchable: boolean
  readonly isSco: boolean
  readonly depth: number
}

/** The activities of the package as a list in their order, each with its depth. */
export function flattenItems(items: readonly ScormItem[], depth = 0): readonly ScormRow[] {
  return items.flatMap((item) => [
    { id: item.id, title: item.title, launchable: item.launchable, isSco: item.is_sco, depth },
    ...flattenItems(item.items, depth + 1),
  ])
}

/** What can be opened after the given item, if anything. */
export function nextItem(rows: readonly ScormRow[], id: string): ScormRow | null {
  const index = rows.findIndex((row) => row.id === id)
  return index < 0 ? null : (rows.slice(index + 1).find((row) => row.launchable) ?? null)
}

export type ScormProgress = 'passed' | 'failed' | 'completed' | 'incomplete' | 'not_attempted'

/** One word for the two statuses SCORM keeps. */
export function progressOf(
  state: Pick<ScormScoState | ScormAttempt, 'completion_status' | 'success_status'> | undefined,
): ScormProgress {
  if (state === undefined) {
    return 'not_attempted'
  }
  if (state.success_status !== 'unknown') {
    return state.success_status
  }
  if (state.completion_status === 'completed') {
    return 'completed'
  }
  return state.completion_status === 'not attempted' ? 'not_attempted' : 'incomplete'
}

// ---- starting ----

export type ScormStartBlocker = 'not_open' | 'closed' | 'exhausted' | 'participants_only'

/** Why the participant cannot start or resume now, or null if they can. */
export function scormStartBlocker(detail: ScormDetail, nowMs: number): ScormStartBlocker | null {
  if (detail.can_start) {
    return null
  }
  if (!detail.is_open) {
    const { open_at } = detail.settings
    return open_at !== null && Date.parse(open_at) > nowMs ? 'not_open' : 'closed'
  }
  return detail.attempts_left === 0 ? 'exhausted' : 'participants_only'
}

// ---- time ----

type DurationUnit = 'hour' | 'minute' | 'second'

const durationFormatters = new Map<string, Intl.NumberFormat>()

function formatUnit(value: number, unit: DurationUnit, locale: SiteLocale): string {
  const key = `${locale}:${unit}`
  let formatter = durationFormatters.get(key)
  if (formatter === undefined) {
    formatter = new Intl.NumberFormat(locale, { style: 'unit', unit, unitDisplay: 'short' })
    durationFormatters.set(key, formatter)
  }
  return formatter.format(value)
}

/** Time spent, such as "1 h 5 min": seconds only matter below an hour. */
export function formatDuration(totalSeconds: number, locale: SiteLocale): string {
  const total = Math.max(0, Math.floor(totalSeconds))
  const hours = Math.floor(total / 3600)
  const minutes = Math.floor(total / 60) % 60
  const seconds = total % 60
  const parts: readonly (readonly [number, DurationUnit])[] =
    hours > 0
      ? [
          [hours, 'hour'],
          [minutes, 'minute'],
        ]
      : [
          [minutes, 'minute'],
          [seconds, 'second'],
        ]
  const shown = parts.filter(([value]) => value > 0)
  return shown.length === 0
    ? formatUnit(0, 'second', locale)
    : shown.map(([value, unit]) => formatUnit(value, unit, locale)).join(' ')
}

/** Longest delay a timer takes, which is almost 25 days. */
const MAX_TIMER_MS = 2 ** 31 - 1

/** How long until a time, for a timer; null without one or if it is too far away. */
export function delayUntil(timestamp: string | null, nowMs: number, beforeMs = 0): number | null {
  if (timestamp === null) {
    return null
  }
  const delay = Date.parse(timestamp) - beforeMs - nowMs
  return Number.isNaN(delay) || delay > MAX_TIMER_MS ? null : Math.max(delay, 0)
}

// ---- settings ----

/** Blank sets no passing score: the package decides who passes. */
export function parsePassingScore(
  raw: string,
  maxScore: number,
): { readonly ok: true; readonly value: number | null } | { readonly ok: false } {
  if (raw.trim() === '') {
    return { ok: true, value: null }
  }
  const value = parseDecimal(raw)
  // Two decimals, as for every score.
  const valid = value !== null && value <= maxScore && /^\s*\d+([.,]\d{1,2})?\s*$/.test(raw)
  return valid ? { ok: true, value } : { ok: false }
}
