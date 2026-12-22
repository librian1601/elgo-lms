import type {
  EmptyTrashResult,
  TrashCounts,
  TrashEntityType,
  TrashItem,
  TrashList,
  TrashPurgeFailure,
  TrashPurgeResult,
  TrashSettings,
} from './types.ts'

// Runtime checks of the recycle bin responses. They import nothing that needs
// Vite, so the node test runner can load them.

const ENTITY_TYPES: ReadonlySet<string> = new Set<TrashEntityType>([
  'course',
  'section',
  'activity',
  'category',
  'user',
])
const RESTORE_BLOCKERS: ReadonlySet<string> = new Set<NonNullable<TrashItem['restore_blocker']>>([
  'parent_deleted',
  'code_conflict',
  'slug_conflict',
  'email_conflict',
  'username_conflict',
])
const PURGE_BLOCKERS: ReadonlySet<string> = new Set<NonNullable<TrashItem['purge_blocker']>>([
  'entity_in_use',
])

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isCount(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0
}

function isOptionalString(value: unknown): value is string | undefined {
  return value === undefined || typeof value === 'string'
}

function isOptionalMember(value: unknown, members: ReadonlySet<string>): boolean {
  return value === undefined || (typeof value === 'string' && members.has(value))
}

export function isTrashEntityType(value: unknown): value is TrashEntityType {
  return typeof value === 'string' && ENTITY_TYPES.has(value)
}

export function isTrashItem(value: unknown): value is TrashItem {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['id'] === 'string' &&
    isTrashEntityType(value['entity_type']) &&
    typeof value['title'] === 'string' &&
    typeof value['subtitle'] === 'string' &&
    isOptionalString(value['parent_label']) &&
    typeof value['deleted_at'] === 'string' &&
    isCount(value['estimated_bytes']) &&
    typeof value['can_restore'] === 'boolean' &&
    isOptionalMember(value['restore_blocker'], RESTORE_BLOCKERS) &&
    typeof value['can_purge'] === 'boolean' &&
    isOptionalMember(value['purge_blocker'], PURGE_BLOCKERS)
  )
}

function isTrashCounts(value: unknown): value is TrashCounts {
  if (!isRecord(value)) {
    return false
  }
  return ['all', 'course', 'section', 'activity', 'category', 'user'].every((key) =>
    isCount(value[key]),
  )
}

export function isTrashList(value: unknown): value is TrashList {
  if (!isRecord(value)) {
    return false
  }
  const items = value['items']
  return (
    Array.isArray(items) &&
    items.every(isTrashItem) &&
    isCount(value['total']) &&
    isCount(value['limit']) &&
    isCount(value['offset']) &&
    isTrashCounts(value['counts']) &&
    isCount(value['reclaimable_bytes'])
  )
}

export function isTrashSettings(value: unknown): value is TrashSettings {
  return (
    isRecord(value) && isCount(value['retention_days']) && isOptionalString(value['updated_at'])
  )
}

function isTrashPurgeFailure(value: unknown): value is TrashPurgeFailure {
  if (!isRecord(value)) {
    return false
  }
  return (
    isTrashEntityType(value['entity_type']) &&
    typeof value['id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['code'] === 'string' &&
    typeof value['message'] === 'string'
  )
}

export function isEmptyTrashResult(value: unknown): value is EmptyTrashResult {
  if (!isRecord(value)) {
    return false
  }
  const errors = value['errors']
  return (
    isCount(value['purged_count']) &&
    isCount(value['skipped_count']) &&
    isCount(value['freed_bytes']) &&
    Array.isArray(errors) &&
    errors.every(isTrashPurgeFailure)
  )
}

export function isTrashPurgeResult(value: unknown): value is TrashPurgeResult {
  if (!isRecord(value)) {
    return false
  }
  return (
    isTrashEntityType(value['entity_type']) &&
    typeof value['id'] === 'string' &&
    isCount(value['freed_bytes']) &&
    isCount(value['deleted_files'])
  )
}
