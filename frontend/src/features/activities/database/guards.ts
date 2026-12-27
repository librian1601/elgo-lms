import { isActivity } from '../guards.ts'
import type {
  DatabaseCounts,
  DatabaseDetail,
  DatabaseEntry,
  DatabaseEntryDetail,
  DatabaseEntryPage,
  DatabaseEntryPayload,
  DatabaseEntryStatus,
  DatabaseEntryValue,
  DatabaseEntryValueInput,
  DatabaseField,
  DatabaseFieldInput,
  DatabaseFieldList,
  DatabaseFieldType,
  DatabaseFileValue,
  DatabasePerson,
  DatabaseSettings,
  DatabaseWindowStatus,
} from './types.ts'

export const DATABASE_FIELD_TYPES: readonly DatabaseFieldType[] = [
  'text',
  'textarea',
  'number',
  'date',
  'url',
  'select',
  'multiselect',
  'checkbox',
  'file',
  'image',
]

export const SORTABLE_FIELD_TYPES: ReadonlySet<DatabaseFieldType> = new Set([
  'text',
  'url',
  'select',
  'number',
  'date',
])

export const FILTERABLE_FIELD_TYPES: ReadonlySet<DatabaseFieldType> = new Set([
  'select',
  'multiselect',
  'checkbox',
])

export const MAX_DATABASE_ENTRIES_PER_USER = 1000
export const MAX_DATABASE_OPTIONS = 100

const FIELD_TYPE_SET: ReadonlySet<string> = new Set<DatabaseFieldType>(DATABASE_FIELD_TYPES)
const ENTRY_STATUS_SET: ReadonlySet<string> = new Set<DatabaseEntryStatus>(['approved', 'pending'])
const WINDOW_STATUS_SET: ReadonlySet<string> = new Set<DatabaseWindowStatus>([
  'open',
  'not_open',
  'closed',
])
const ALLOWED_IMAGE_MIMES: ReadonlySet<string> = new Set([
  'image/png',
  'image/jpeg',
  'image/webp',
])
const ALLOWED_IMAGE_EXT_RE = /\.(png|jpe?g|webp)$/i

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

const isString = (v: unknown): v is string => typeof v === 'string'
const isNumber = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v)
const isBool = (v: unknown): v is boolean => typeof v === 'boolean'

function optional(value: unknown, check: (item: unknown) => boolean): boolean {
  return value === undefined || check(value)
}

function nullable(value: unknown, check: (item: unknown) => boolean): boolean {
  return value === undefined || value === null || check(value)
}

function listOf<T>(value: unknown, check: (item: unknown) => item is T): value is T[] {
  return Array.isArray(value) && value.every(check)
}

export function isDatabaseFieldType(value: unknown): value is DatabaseFieldType {
  return isString(value) && FIELD_TYPE_SET.has(value)
}

export function isDatabasePerson(value: unknown): value is DatabasePerson {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['full_name']) &&
    optional(value['email'], isString) &&
    optional(value['avatar_url'], isString)
  )
}

export function isDatabaseSettings(value: unknown): value is DatabaseSettings {
  return (
    isRecord(value) &&
    isString(value['activity_id']) &&
    isBool(value['require_approval']) &&
    isBool(value['allow_student_entries']) &&
    nullable(value['max_entries_per_user'], isNumber) &&
    optional(value['open_at'], isString) &&
    optional(value['close_at'], isString) &&
    isString(value['created_at']) &&
    isString(value['updated_at'])
  )
}

export function isDatabaseField(value: unknown): value is DatabaseField {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['activity_id']) &&
    isNumber(value['position']) &&
    isString(value['name']) &&
    isDatabaseFieldType(value['field_type']) &&
    isString(value['description']) &&
    isBool(value['required']) &&
    isBool(value['show_in_list']) &&
    listOf(value['options'], isString) &&
    isBool(value['locked']) &&
    isString(value['created_at']) &&
    isString(value['updated_at'])
  )
}

export function isDatabaseFieldList(value: unknown): value is DatabaseFieldList {
  return isRecord(value) && listOf(value['items'], isDatabaseField)
}

function isDatabaseCounts(value: unknown): value is DatabaseCounts {
  return (
    isRecord(value) &&
    isNumber(value['approved_count']) &&
    isNumber(value['pending_count']) &&
    isNumber(value['my_entries_count'])
  )
}

export function isDatabaseDetail(value: unknown): value is DatabaseDetail {
  return (
    isRecord(value) &&
    isActivity(value['activity']) &&
    isDatabaseSettings(value['settings']) &&
    listOf(value['fields'], isDatabaseField) &&
    isDatabaseCounts(value['counts']) &&
    isBool(value['can_manage']) &&
    isBool(value['can_add_entry']) &&
    isString(value['window_status']) &&
    WINDOW_STATUS_SET.has(value['window_status']) &&
    isNumber(value['max_upload_bytes']) &&
    isNumber(value['max_image_bytes'])
  )
}

export function isDatabaseFileValue(value: unknown): value is DatabaseFileValue {
  return (
    isRecord(value) &&
    isString(value['file_name']) &&
    isNumber(value['file_size']) &&
    isString(value['mime_type']) &&
    isString(value['download_url']) &&
    isString(value['download_expires_at'])
  )
}

export function isDatabaseEntryValue(value: unknown): value is DatabaseEntryValue {
  return (
    isRecord(value) &&
    isString(value['field_id']) &&
    isDatabaseFieldType(value['field_type']) &&
    optional(value['value_text'], isString) &&
    optional(value['value_number'], isNumber) &&
    optional(value['value_bool'], isBool) &&
    optional(value['value_date'], isString) &&
    optional(value['value_options'], (items) => listOf(items, isString)) &&
    optional(value['file'], isDatabaseFileValue)
  )
}

export function isDatabaseEntry(value: unknown): value is DatabaseEntry {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['activity_id']) &&
    isDatabasePerson(value['author']) &&
    isString(value['status']) &&
    ENTRY_STATUS_SET.has(value['status']) &&
    optional(value['approved_by'], isDatabasePerson) &&
    optional(value['approved_at'], isString) &&
    isString(value['created_at']) &&
    isString(value['updated_at']) &&
    isBool(value['can_edit']) &&
    isBool(value['can_delete']) &&
    isBool(value['can_approve']) &&
    listOf(value['values'], isDatabaseEntryValue)
  )
}

export function isDatabaseEntryPage(value: unknown): value is DatabaseEntryPage {
  return (
    isRecord(value) &&
    listOf(value['items'], isDatabaseEntry) &&
    isNumber(value['total']) &&
    isNumber(value['limit']) &&
    isNumber(value['offset'])
  )
}

export function isDatabaseEntryDetail(value: unknown): value is DatabaseEntryDetail {
  return (
    isRecord(value) &&
    isDatabaseEntry(value['entry']) &&
    listOf(value['fields'], isDatabaseField) &&
    optional(value['previous_entry_id'], isString) &&
    optional(value['next_entry_id'], isString)
  )
}

// ---- Pure Validation & Formatting Helpers ----

export function parseMaxEntriesPerUser(
  raw: string,
): { readonly ok: true; readonly value: number | null } | { readonly ok: false } {
  const trimmed = raw.trim()
  if (trimmed === '') {
    return { ok: true, value: null }
  }
  if (!/^\d+$/.test(trimmed)) {
    return { ok: false }
  }
  const parsed = Number.parseInt(trimmed, 10)
  if (parsed < 1 || parsed > MAX_DATABASE_ENTRIES_PER_USER) {
    return { ok: false }
  }
  return { ok: true, value: parsed }
}

export interface DatabaseFieldDraft {
  readonly name: string
  readonly fieldType: DatabaseFieldType
  readonly description: string
  readonly required: boolean
  readonly showInList: boolean
  readonly optionsText: string
}

export type DatabaseFieldDraftProblem =
  | { readonly field: 'name'; readonly kind: 'required' | 'too_long' }
  | { readonly field: 'options'; readonly kind: 'required' | 'duplicate' | 'too_many' }

export function parseOptionsText(
  raw: string,
):
  | { readonly ok: true; readonly options: string[] }
  | { readonly ok: false; readonly kind: 'required' | 'duplicate' | 'too_many' } {
  const lines = raw
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0)
  if (lines.length === 0) {
    return { ok: false, kind: 'required' }
  }
  if (lines.length > MAX_DATABASE_OPTIONS) {
    return { ok: false, kind: 'too_many' }
  }
  const seen = new Set<string>()
  for (const opt of lines) {
    const lower = opt.toLocaleLowerCase()
    if (seen.has(lower)) {
      return { ok: false, kind: 'duplicate' }
    }
    seen.add(lower)
  }
  return { ok: true, options: lines }
}

export function parseDatabaseFieldDraft(
  draft: DatabaseFieldDraft,
):
  | { readonly ok: true; readonly value: DatabaseFieldInput }
  | { readonly ok: false; readonly problem: DatabaseFieldDraftProblem } {
  const name = draft.name.trim()
  if (name === '') {
    return { ok: false, problem: { field: 'name', kind: 'required' } }
  }
  if (name.length > 120) {
    return { ok: false, problem: { field: 'name', kind: 'too_long' } }
  }

  let options: string[] = []
  if (draft.fieldType === 'select' || draft.fieldType === 'multiselect') {
    const parsedOpts = parseOptionsText(draft.optionsText)
    if (!parsedOpts.ok) {
      return { ok: false, problem: { field: 'options', kind: parsedOpts.kind } }
    }
    options = parsedOpts.options
  }

  return {
    ok: true,
    value: {
      name,
      field_type: draft.fieldType,
      description: draft.description.trim(),
      required: draft.required,
      show_in_list: draft.showInList,
      options,
    },
  }
}

export function isSafeHttpUrl(raw: string): boolean {
  const trimmed = raw.trim()
  if (trimmed === '') {
    return false
  }
  try {
    const parsed = new URL(trimmed)
    return (parsed.protocol === 'http:' || parsed.protocol === 'https:') && parsed.host.length > 0
  } catch {
    return false
  }
}

export function isValidIsoDate(raw: string): boolean {
  const trimmed = raw.trim()
  if (!/^\d{4}-\d{2}-\d{2}$/.test(trimmed)) {
    return false
  }
  const [yStr, mStr, dStr] = trimmed.split('-')
  const y = Number(yStr)
  const m = Number(mStr)
  const d = Number(dStr)
  const dt = new Date(Date.UTC(y, m - 1, d))
  return dt.getUTCFullYear() === y && dt.getUTCMonth() === m - 1 && dt.getUTCDate() === d
}

export function parseSignedNumber(raw: string): number | null {
  const normalized = raw.trim().replace(',', '.')
  if (!/^-?\d+(\.\d+)?$/.test(normalized)) {
    return null
  }
  const value = Number(normalized)
  if (!Number.isFinite(value) || Math.abs(value) >= 1e14) {
    return null
  }
  return value
}

export function isAllowedRasterImageFile(file: Pick<File, 'name' | 'type'>): boolean {
  const mime = file.type.trim().toLowerCase()
  if (mime === 'image/svg+xml' || /\.svgz?$/i.test(file.name)) {
    return false
  }
  if (mime !== '' && !ALLOWED_IMAGE_MIMES.has(mime)) {
    return false
  }
  return mime !== '' || ALLOWED_IMAGE_EXT_RE.test(file.name)
}

export interface EntryFieldDraft {
  readonly text: string
  readonly checked: boolean
  readonly options: readonly string[]
  readonly file: File | null
  readonly removeFile: boolean
}

export const EMPTY_ENTRY_FIELD_DRAFT: EntryFieldDraft = Object.freeze({
  text: '',
  checked: false,
  options: [],
  file: null,
  removeFile: false,
})

export type EntryDraftProblem =
  | { readonly fieldId: string; readonly kind: 'required' }
  | { readonly fieldId: string; readonly kind: 'invalid_number' }
  | { readonly fieldId: string; readonly kind: 'invalid_date' }
  | { readonly fieldId: string; readonly kind: 'invalid_url' }
  | { readonly fieldId: string; readonly kind: 'invalid_option' }
  | { readonly fieldId: string; readonly kind: 'file_too_large'; readonly limit: number }
  | { readonly fieldId: string; readonly kind: 'invalid_image_type' }

export function buildEntryValueMap(entry: DatabaseEntry): Map<string, DatabaseEntryValue> {
  return new Map(entry.values.map((v) => [v.field_id, v]))
}

export function initialEntryDrafts(
  fields: readonly DatabaseField[],
  existing?: DatabaseEntry,
): Record<string, EntryFieldDraft> {
  const byField = existing !== undefined ? buildEntryValueMap(existing) : new Map<string, DatabaseEntryValue>()
  const out: Record<string, EntryFieldDraft> = {}
  for (const field of fields) {
    const val = byField.get(field.id)
    if (val === undefined) {
      out[field.id] = { ...EMPTY_ENTRY_FIELD_DRAFT, options: [] }
      continue
    }
    let text = ''
    if (field.field_type === 'number' && val.value_number !== undefined) {
      text = String(val.value_number)
    } else if (field.field_type === 'date' && val.value_date !== undefined) {
      text = val.value_date
    } else if (val.value_text !== undefined) {
      text = val.value_text
    }
    out[field.id] = {
      text,
      checked: val.value_bool === true,
      options: val.value_options !== undefined ? [...val.value_options] : [],
      file: null,
      removeFile: false,
    }
  }
  return out
}

function isBlankRichHtml(html: string): boolean {
  if (/<img\b/i.test(html)) {
    return false
  }
  return html.replace(/<[^>]*>/g, '').replace(/&nbsp;/g, ' ').trim() === ''
}

export function parseEntryDraftValues(
  fields: readonly DatabaseField[],
  drafts: Readonly<Record<string, EntryFieldDraft>>,
  existing: DatabaseEntry | undefined,
  maxUploadBytes: number,
  maxImageBytes: number,
):
  | {
      readonly ok: true
      readonly payload: DatabaseEntryPayload
      readonly files: Readonly<Record<string, File>>
    }
  | { readonly ok: false; readonly problem: EntryDraftProblem } {
  const existingMap =
    existing !== undefined ? buildEntryValueMap(existing) : new Map<string, DatabaseEntryValue>()
  const values: DatabaseEntryValueInput[] = []
  const files: Record<string, File> = {}

  for (const field of fields) {
    const draft = drafts[field.id] ?? EMPTY_ENTRY_FIELD_DRAFT
    const prev = existingMap.get(field.id)

    switch (field.field_type) {
      case 'text': {
        const trimmed = draft.text.trim()
        if (trimmed === '') {
          if (field.required) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, value_text: null })
        } else {
          values.push({ field_id: field.id, value_text: trimmed })
        }
        break
      }
      case 'textarea': {
        if (isBlankRichHtml(draft.text)) {
          if (field.required) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, value_text: null })
        } else {
          values.push({ field_id: field.id, value_text: draft.text })
        }
        break
      }
      case 'number': {
        const trimmed = draft.text.trim()
        if (trimmed === '') {
          if (field.required) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, value_number: null })
        } else {
          const parsed = parseSignedNumber(trimmed)
          if (parsed === null) {
            return { ok: false, problem: { fieldId: field.id, kind: 'invalid_number' } }
          }
          values.push({ field_id: field.id, value_number: parsed })
        }
        break
      }
      case 'date': {
        const trimmed = draft.text.trim()
        if (trimmed === '') {
          if (field.required) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, value_date: null })
        } else {
          if (!isValidIsoDate(trimmed)) {
            return { ok: false, problem: { fieldId: field.id, kind: 'invalid_date' } }
          }
          values.push({ field_id: field.id, value_date: trimmed })
        }
        break
      }
      case 'url': {
        const trimmed = draft.text.trim()
        if (trimmed === '') {
          if (field.required) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, value_text: null })
        } else {
          if (!isSafeHttpUrl(trimmed)) {
            return { ok: false, problem: { fieldId: field.id, kind: 'invalid_url' } }
          }
          values.push({ field_id: field.id, value_text: trimmed })
        }
        break
      }
      case 'select': {
        const trimmed = draft.text.trim()
        if (trimmed === '') {
          if (field.required) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, value_text: null })
        } else {
          if (!field.options.includes(trimmed)) {
            return { ok: false, problem: { fieldId: field.id, kind: 'invalid_option' } }
          }
          values.push({ field_id: field.id, value_text: trimmed })
        }
        break
      }
      case 'multiselect': {
        const allowed = new Set(field.options)
        for (const opt of draft.options) {
          if (!allowed.has(opt)) {
            return { ok: false, problem: { fieldId: field.id, kind: 'invalid_option' } }
          }
        }
        if (draft.options.length === 0) {
          if (field.required) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, value_options: [] })
        } else {
          values.push({ field_id: field.id, value_options: [...draft.options] })
        }
        break
      }
      case 'checkbox': {
        if (field.required && !draft.checked) {
          return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
        }
        values.push({ field_id: field.id, value_bool: draft.checked })
        break
      }
      case 'file': {
        if (draft.file !== null) {
          if (draft.file.size > maxUploadBytes) {
            return {
              ok: false,
              problem: { fieldId: field.id, kind: 'file_too_large', limit: maxUploadBytes },
            }
          }
          files[field.id] = draft.file
          values.push({ field_id: field.id, remove_file: false })
        } else if (draft.removeFile) {
          if (field.required) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, remove_file: true })
        } else {
          if (field.required && prev?.file === undefined) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, remove_file: false })
        }
        break
      }
      case 'image': {
        if (draft.file !== null) {
          if (!isAllowedRasterImageFile(draft.file)) {
            return { ok: false, problem: { fieldId: field.id, kind: 'invalid_image_type' } }
          }
          if (draft.file.size > maxImageBytes) {
            return {
              ok: false,
              problem: { fieldId: field.id, kind: 'file_too_large', limit: maxImageBytes },
            }
          }
          files[field.id] = draft.file
          values.push({ field_id: field.id, remove_file: false })
        } else if (draft.removeFile) {
          if (field.required) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, remove_file: true })
        } else {
          if (field.required && prev?.file === undefined) {
            return { ok: false, problem: { fieldId: field.id, kind: 'required' } }
          }
          values.push({ field_id: field.id, remove_file: false })
        }
        break
      }
    }
  }

  return { ok: true, payload: { values }, files }
}

/** Strips HTML tags to produce compact plain-text excerpts for list views. */
export function stripHtmlPreview(html: string, maxLength = 120): string {
  const plain = html
    .replace(/<[^>]*>/g, ' ')
    .replace(/&nbsp;/g, ' ')
    .replace(/&amp;/g, '&')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/\s+/g, ' ')
    .trim()
  if (plain.length <= maxLength) {
    return plain
  }
  return `${plain.slice(0, maxLength - 1).trimEnd()}…`
}
