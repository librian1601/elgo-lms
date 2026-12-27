import { isRecord } from '../../../api/types.ts'
import { checkPackageFile } from '../imscp/imscpLogic.ts'
import type { PackageFileProblem } from '../imscp/imscpLogic.ts'
import type { FrameMessage } from '../scorm/scormLogic.ts'
import type {
  H5pDetail,
  H5pLaunch,
  H5pResult,
  H5pStatement,
  H5pStatementResult,
  H5pStatementScore,
  H5pStatus,
} from './types.ts'

// ---- package ----

/** What can be told about an H5P package before it is uploaded. */
export function checkH5pFile(
  file: Pick<File, 'name' | 'size'> | null,
  limitBytes: number,
): PackageFileProblem | null {
  return checkPackageFile(file, limitBytes, 'h5p')
}

/** "H5P.InteractiveVideo" as people read it: "Interactive Video". */
export function contentTypeName(mainLibrary: string): string {
  return mainLibrary.replace(/^H5P\./, '').replace(/([a-z\d])([A-Z])/g, '$1 $2')
}

// ---- statements of the content ----

const VERBS: ReadonlySet<unknown> = new Set([
  'attempted',
  'answered',
  'progressed',
  'completed',
  'passed',
  'failed',
])

/** The server takes no larger scores, and no other form of duration. */
const MAX_SCORE = 1e6
const DURATION = /^PT(?=\d)(\d{1,9}H)?(\d{1,9}M)?(\d{1,9}(\.\d{1,9})?S)?$/
const MAX_DURATION_LENGTH = 40

function boundedNumber(value: unknown, limit: number): number | undefined {
  return typeof value === 'number' && Math.abs(value) <= limit ? value : undefined
}

/**
 * The score as the server accepts it. Content divides by zero or reports more
 * than its maximum at times; without its score the statement still counts.
 */
function readScore(value: unknown): H5pStatementScore | undefined {
  if (!isRecord(value)) {
    return undefined
  }
  const raw = boundedNumber(value['raw'], MAX_SCORE)
  const min = boundedNumber(value['min'], MAX_SCORE)
  const max = boundedNumber(value['max'], MAX_SCORE)
  const scaled = boundedNumber(value['scaled'], 1)
  const contradictory =
    (min !== undefined && max !== undefined && max < min) ||
    (raw !== undefined && min !== undefined && raw < min) ||
    (raw !== undefined && max !== undefined && raw > max)
  if (contradictory || (raw === undefined && scaled === undefined)) {
    return undefined
  }
  return {
    ...(raw !== undefined ? { raw } : {}),
    ...(min !== undefined ? { min } : {}),
    ...(max !== undefined ? { max } : {}),
    ...(scaled !== undefined ? { scaled } : {}),
  }
}

function readResult(statement: Record<string, unknown>): H5pStatementResult {
  const score = readScore(statement['score'])
  const { completion, success, duration } = statement
  return {
    ...(score !== undefined ? { score } : {}),
    ...(typeof completion === 'boolean' ? { completion } : {}),
    ...(typeof success === 'boolean' ? { success } : {}),
    ...(typeof duration === 'string' &&
    duration.length <= MAX_DURATION_LENGTH &&
    DURATION.test(duration)
      ? { duration }
      : {}),
  }
}

/**
 * Reads a message as an xAPI statement of the H5P player, or null. Any page may
 * post to this window: only the frame of the player counts, which has no origin
 * in its sandbox, with the nonce of this launch. The statement is the content's
 * word; the server checks it again and records it for whoever is signed in.
 */
export function readStatement(
  event: FrameMessage,
  frame: unknown,
  launch: Pick<H5pLaunch, 'nonce'>,
): H5pStatement | null {
  if (frame === null || frame === undefined || event.source !== frame || event.origin !== 'null') {
    return null
  }
  const { data } = event
  if (!isRecord(data) || data['nonce'] !== launch.nonce || data['type'] !== 'statement') {
    return null
  }
  const { statement } = data
  if (!isRecord(statement)) {
    return null
  }
  const { sequence, verb, is_root: isRoot } = statement
  if (
    typeof sequence !== 'number' ||
    !Number.isInteger(sequence) ||
    sequence < 1 ||
    sequence > 2 ** 31 - 1 ||
    typeof verb !== 'string' ||
    !VERBS.has(verb) ||
    typeof isRoot !== 'boolean'
  ) {
    return null
  }
  const result = readResult(statement)
  return {
    sequence,
    verb,
    is_root: isRoot,
    ...(Object.keys(result).length > 0 ? { result } : {}),
  }
}

// ---- results ----

export type H5pProgress = H5pStatus | 'not_started'

export function progressOf(result: H5pResult | null): H5pProgress {
  return result?.status ?? 'not_started'
}

export interface ScoreSummary {
  /** Null when the content only reported a share. */
  readonly points: { readonly raw: number; readonly max: number | null } | null
  /** Whole percent, or null when the score has no scale. */
  readonly percent: number | null
}

/** The best score of a result, or null while there is none. */
export function summarizeScore(
  result: Pick<H5pResult, 'score_raw' | 'score_min' | 'score_max' | 'score_scaled'> | null,
): ScoreSummary | null {
  if (result === null) {
    return null
  }
  const { score_raw: raw, score_min: min, score_max: max, score_scaled: scaled } = result
  if (raw === null && scaled === null) {
    return null
  }
  const lowest = min ?? 0
  const share =
    scaled ?? (raw !== null && max !== null && max > lowest ? (raw - lowest) / (max - lowest) : null)
  return {
    points: raw === null ? null : { raw, max },
    percent: share === null ? null : Math.round(share * 100),
  }
}

// ---- time window ----

export type H5pStartBlocker = 'not_open' | 'closed' | 'participants_only'

/** Why the content cannot be opened now, or null if it can. */
export function h5pStartBlocker(detail: H5pDetail, nowMs: number): H5pStartBlocker | null {
  if (detail.can_start) {
    return null
  }
  if (detail.is_open) {
    return 'participants_only'
  }
  return detail.open_at !== null && Date.parse(detail.open_at) > nowMs ? 'not_open' : 'closed'
}

/** When the activity opens or closes next, if it does. */
export function nextWindowChange(
  detail: Pick<H5pDetail, 'open_at' | 'close_at'>,
  nowMs: number,
): string | null {
  const isAhead = (time: string | null) => time !== null && Date.parse(time) > nowMs
  return [detail.open_at, detail.close_at].find(isAhead) ?? null
}
