import { isRecord } from '../../../api/types.ts'
import { isActivity } from '../guards.ts'
import type { ImscpDetail, ImscpPackage, ImscpProgress, PackageLaunch, PackageTocItem } from './types.ts'

const isString = (value: unknown): value is string => typeof value === 'string'
const isNumber = (value: unknown): value is number =>
  typeof value === 'number' && Number.isFinite(value)
const isNullableString = (value: unknown): value is string | null =>
  value === null || isString(value)

export function isPackageTocItem(value: unknown): value is PackageTocItem {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['title']) &&
    isNullableString(value['href']) &&
    Array.isArray(value['items']) &&
    value['items'].every(isPackageTocItem)
  )
}

function isImscpPackage(value: unknown): value is ImscpPackage {
  return (
    isRecord(value) &&
    isString(value['revision_id']) &&
    isString(value['filename']) &&
    isNumber(value['size']) &&
    isNumber(value['file_count']) &&
    isNumber(value['total_extracted_bytes']) &&
    isNumber(value['page_count']) &&
    isString(value['manifest_title']) &&
    isString(value['default_entry_path']) &&
    isString(value['uploaded_at'])
  )
}

export function isImscpProgress(value: unknown): value is ImscpProgress {
  return (
    isRecord(value) &&
    isString(value['revision_id']) &&
    isNullableString(value['last_item_id']) &&
    Array.isArray(value['visited_item_ids']) &&
    value['visited_item_ids'].every(isString) &&
    typeof value['completed'] === 'boolean'
  )
}

export function isImscpDetail(value: unknown): value is ImscpDetail {
  return (
    isRecord(value) &&
    isActivity(value['activity']) &&
    isImscpPackage(value['package']) &&
    Array.isArray(value['toc']) &&
    value['toc'].every(isPackageTocItem) &&
    isImscpProgress(value['progress']) &&
    typeof value['can_manage'] === 'boolean' &&
    isNumber(value['max_upload_bytes'])
  )
}

export function isPackageLaunch(value: unknown): value is PackageLaunch {
  return (
    isRecord(value) &&
    isString(value['token']) &&
    isString(value['base_path']) &&
    // The player frames this address: it must stay on the package route.
    value['base_path'].startsWith('/pkg/') &&
    isString(value['revision_id']) &&
    isString(value['expires_at'])
  )
}
