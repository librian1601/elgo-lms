import { isRecord } from '../../../api/types.ts'
import { isActivity } from '../guards.ts'
import type {
  ScormAttempt,
  ScormAttemptPage,
  ScormAttemptRow,
  ScormAttemptStatus,
  ScormCompletionStatus,
  ScormDetail,
  ScormGradingMethod,
  ScormItem,
  ScormLaunch,
  ScormPackage,
  ScormScoState,
  ScormSettings,
  ScormSuccessStatus,
  ScormVersion,
} from './types.ts'

const VERSIONS: ReadonlySet<unknown> = new Set<ScormVersion>(['1.2', '2004'])
const ATTEMPT_STATUSES: ReadonlySet<unknown> = new Set<ScormAttemptStatus>([
  'in_progress',
  'completed',
])
const COMPLETION_STATUSES: ReadonlySet<unknown> = new Set<ScormCompletionStatus>([
  'completed',
  'incomplete',
  'not attempted',
  'unknown',
])
const SUCCESS_STATUSES: ReadonlySet<unknown> = new Set<ScormSuccessStatus>([
  'passed',
  'failed',
  'unknown',
])
export const SCORM_GRADING_METHODS: readonly ScormGradingMethod[] = ['highest', 'latest', 'average']

const isString = (value: unknown): value is string => typeof value === 'string'
const isBoolean = (value: unknown): value is boolean => typeof value === 'boolean'
const isNumber = (value: unknown): value is number =>
  typeof value === 'number' && Number.isFinite(value)

function isNullable(value: unknown, check: (item: unknown) => boolean): boolean {
  return value === null || check(value)
}

function isGradingMethod(value: unknown): value is ScormGradingMethod {
  return SCORM_GRADING_METHODS.some((method) => method === value)
}

function isScormPackage(value: unknown): value is ScormPackage {
  return (
    isRecord(value) &&
    isString(value['revision_id']) &&
    VERSIONS.has(value['version']) &&
    isString(value['filename']) &&
    isNumber(value['size']) &&
    isNumber(value['file_count']) &&
    isNumber(value['total_extracted_bytes']) &&
    isNumber(value['sco_count']) &&
    isString(value['manifest_title']) &&
    isString(value['default_sco_id']) &&
    isString(value['uploaded_at'])
  )
}

function isScormItem(value: unknown): value is ScormItem {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['title']) &&
    isBoolean(value['launchable']) &&
    isBoolean(value['is_sco']) &&
    Array.isArray(value['items']) &&
    value['items'].every(isScormItem)
  )
}

function isScormSettings(value: unknown): value is ScormSettings {
  return (
    isRecord(value) &&
    isNumber(value['max_score']) &&
    isNullable(value['max_attempts'], isNumber) &&
    isGradingMethod(value['grading_method']) &&
    isNullable(value['passing_score'], isNumber) &&
    isNullable(value['open_at'], isString) &&
    isNullable(value['close_at'], isString)
  )
}

export function isScormAttempt(value: unknown): value is ScormAttempt {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isNumber(value['attempt_number']) &&
    ATTEMPT_STATUSES.has(value['status']) &&
    COMPLETION_STATUSES.has(value['completion_status']) &&
    SUCCESS_STATUSES.has(value['success_status']) &&
    isNullable(value['score'], isNumber) &&
    isNullable(value['score_raw'], isNumber) &&
    isNullable(value['score_min'], isNumber) &&
    isNullable(value['score_max'], isNumber) &&
    isNullable(value['score_scaled'], isNumber) &&
    isNumber(value['total_time_seconds']) &&
    isString(value['started_at']) &&
    isString(value['last_accessed_at']) &&
    isNullable(value['completed_at'], isString)
  )
}

function isScormScoState(value: unknown): value is ScormScoState {
  return (
    isRecord(value) &&
    isString(value['sco_id']) &&
    COMPLETION_STATUSES.has(value['completion_status']) &&
    SUCCESS_STATUSES.has(value['success_status']) &&
    isNullable(value['score'], isNumber)
  )
}

export function isScormDetail(value: unknown): value is ScormDetail {
  return (
    isRecord(value) &&
    isActivity(value['activity']) &&
    isScormPackage(value['package']) &&
    Array.isArray(value['scos']) &&
    value['scos'].every(isScormItem) &&
    isScormSettings(value['settings']) &&
    isBoolean(value['is_open']) &&
    isBoolean(value['can_manage']) &&
    isBoolean(value['can_start']) &&
    isNullable(value['attempts_left'], isNumber) &&
    isNullable(value['open_attempt_id'], isString) &&
    isNullable(value['final_score'], isNumber) &&
    Array.isArray(value['attempts']) &&
    value['attempts'].every(isScormAttempt) &&
    Array.isArray(value['sco_states']) &&
    value['sco_states'].every(isScormScoState) &&
    (value['attempt_count'] === undefined || isNumber(value['attempt_count'])) &&
    isNumber(value['max_upload_bytes'])
  )
}

export function isScormLaunch(value: unknown): value is ScormLaunch {
  return (
    isRecord(value) &&
    isString(value['token']) &&
    isString(value['base_path']) &&
    // The player frames this address: it must stay on the package route.
    value['base_path'].startsWith('/pkg/') &&
    isString(value['href']) &&
    isString(value['nonce']) &&
    value['nonce'] !== '' &&
    isString(value['revision_id']) &&
    isString(value['expires_at']) &&
    isString(value['sco_id']) &&
    (value['mode'] === 'normal' || value['mode'] === 'browse') &&
    isNullable(value['attempt'], isScormAttempt)
  )
}

function isScormAttemptRow(value: unknown): value is ScormAttemptRow {
  return (
    isRecord(value) &&
    isScormAttempt(value['attempt']) &&
    isRecord(value['participant']) &&
    isString(value['participant']['user_id']) &&
    isString(value['participant']['full_name']) &&
    (value['participant']['email'] === undefined || isString(value['participant']['email'])) &&
    isNullable(value['final_score'], isNumber)
  )
}

export function isScormAttemptPage(value: unknown): value is ScormAttemptPage {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isScormAttemptRow) &&
    isNumber(value['total']) &&
    isNumber(value['limit']) &&
    isNumber(value['offset']) &&
    isRecord(value['stats']) &&
    isNumber(value['stats']['participant_count']) &&
    isNumber(value['stats']['attempt_count']) &&
    isNumber(value['stats']['completed_count'])
  )
}
