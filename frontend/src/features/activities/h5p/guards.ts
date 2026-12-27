import { isRecord } from '../../../api/types.ts'
import { isActivity } from '../guards.ts'
import type {
  H5pDetail,
  H5pLaunch,
  H5pPackage,
  H5pResult,
  H5pResultPage,
  H5pResultRow,
  H5pStatus,
} from './types.ts'

const STATUSES: ReadonlySet<unknown> = new Set<H5pStatus>([
  'in_progress',
  'completed',
  'passed',
  'failed',
])

const isString = (value: unknown): value is string => typeof value === 'string'
const isBoolean = (value: unknown): value is boolean => typeof value === 'boolean'
const isNumber = (value: unknown): value is number =>
  typeof value === 'number' && Number.isFinite(value)

function isNullable(value: unknown, check: (item: unknown) => boolean): boolean {
  return value === null || check(value)
}

function isH5pPackage(value: unknown): value is H5pPackage {
  return (
    isRecord(value) &&
    isString(value['revision_id']) &&
    isString(value['filename']) &&
    isNumber(value['size']) &&
    isNumber(value['file_count']) &&
    isNumber(value['total_extracted_bytes']) &&
    isString(value['title']) &&
    isString(value['main_library']) &&
    isString(value['main_library_version']) &&
    isString(value['uploaded_at'])
  )
}

export function isH5pResult(value: unknown): value is H5pResult {
  return (
    isRecord(value) &&
    STATUSES.has(value['status']) &&
    isBoolean(value['completed']) &&
    isNullable(value['success'], isBoolean) &&
    isNullable(value['score_raw'], isNumber) &&
    isNullable(value['score_min'], isNumber) &&
    isNullable(value['score_max'], isNumber) &&
    isNullable(value['score_scaled'], isNumber) &&
    isNumber(value['duration_seconds']) &&
    isNumber(value['statement_count']) &&
    isNullable(value['last_verb'], isString) &&
    isString(value['first_interacted_at']) &&
    isNullable(value['completed_at'], isString) &&
    isString(value['updated_at'])
  )
}

export function isH5pDetail(value: unknown): value is H5pDetail {
  return (
    isRecord(value) &&
    isActivity(value['activity']) &&
    isH5pPackage(value['package']) &&
    isNullable(value['open_at'], isString) &&
    isNullable(value['close_at'], isString) &&
    isBoolean(value['is_open']) &&
    isBoolean(value['can_manage']) &&
    isBoolean(value['can_start']) &&
    isNullable(value['result'], isH5pResult) &&
    (value['result_count'] === undefined || isNumber(value['result_count'])) &&
    isNumber(value['max_upload_bytes'])
  )
}

export function isH5pLaunch(value: unknown): value is H5pLaunch {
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
    (value['mode'] === 'normal' || value['mode'] === 'browse')
  )
}

function isH5pResultRow(value: unknown): value is H5pResultRow {
  return (
    isRecord(value) &&
    isH5pResult(value['result']) &&
    isRecord(value['participant']) &&
    isString(value['participant']['user_id']) &&
    isString(value['participant']['full_name']) &&
    (value['participant']['email'] === undefined || isString(value['participant']['email']))
  )
}

export function isH5pResultPage(value: unknown): value is H5pResultPage {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isH5pResultRow) &&
    isNumber(value['total']) &&
    isNumber(value['limit']) &&
    isNumber(value['offset']) &&
    isRecord(value['stats']) &&
    isNumber(value['stats']['participant_count']) &&
    isNumber(value['stats']['completed_count']) &&
    isNumber(value['stats']['passed_count'])
  )
}
