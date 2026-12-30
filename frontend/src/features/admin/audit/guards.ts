import type { AuditLogEntry, AuditLogList } from './types.ts'

// Runtime checks of the audit log responses. They import nothing that needs
// Vite, so the node test runner can load them.

const TEXT_FIELDS = [
  'id',
  'actor_email',
  'actor_name',
  'action',
  'resource_type',
  'resource_id',
  'context_type',
  'ip_address',
  'user_agent',
  'request_id',
  'summary',
  'created_at',
] as const satisfies readonly (keyof AuditLogEntry)[]

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isOptionalString(value: unknown): value is string | undefined {
  return value === undefined || typeof value === 'string'
}

function isStringList(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item) => typeof item === 'string')
}

export function isAuditLogEntry(value: unknown): value is AuditLogEntry {
  return (
    isRecord(value) &&
    TEXT_FIELDS.every((field) => typeof value[field] === 'string') &&
    isOptionalString(value['actor_id']) &&
    isOptionalString(value['context_id']) &&
    isRecord(value['details'])
  )
}

export function isAuditLogList(value: unknown): value is AuditLogList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isAuditLogEntry) &&
    isOptionalString(value['next_cursor']) &&
    isStringList(value['available_actions']) &&
    isStringList(value['available_resource_types'])
  )
}
