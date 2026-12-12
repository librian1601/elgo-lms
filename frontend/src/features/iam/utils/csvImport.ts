import type {
  UserImportExecuteResponse,
  UserImportPreviewResponse,
  UserImportPreviewRow,
  UserImportPreviewStatus,
  UserImportResultRow,
  UserImportRowStatus,
} from '../../../api/types.ts'

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isOptionalString(value: unknown): value is string | undefined {
  return value === undefined || typeof value === 'string'
}

export function isUserImportPreviewStatus(value: unknown): value is UserImportPreviewStatus {
  return value === 'valid' || value === 'error'
}

export function isUserImportPreviewRow(value: unknown): value is UserImportPreviewRow {
  if (!isPlainRecord(value)) {
    return false
  }
  return (
    typeof value['row_number'] === 'number' &&
    typeof value['username'] === 'string' &&
    typeof value['first_name'] === 'string' &&
    typeof value['last_name'] === 'string' &&
    typeof value['email'] === 'string' &&
    typeof value['role'] === 'string' &&
    isOptionalString(value['cohort']) &&
    typeof value['will_generate_password'] === 'boolean' &&
    isUserImportPreviewStatus(value['status']) &&
    isOptionalString(value['error_code']) &&
    isOptionalString(value['message'])
  )
}

export function isUserImportPreviewResponse(value: unknown): value is UserImportPreviewResponse {
  if (!isPlainRecord(value)) {
    return false
  }
  return (
    typeof value['total_rows'] === 'number' &&
    typeof value['valid_rows'] === 'number' &&
    typeof value['error_rows'] === 'number' &&
    Array.isArray(value['rows']) &&
    value['rows'].every(isUserImportPreviewRow)
  )
}

export function isUserImportRowStatus(value: unknown): value is UserImportRowStatus {
  return value === 'created' || value === 'skipped' || value === 'failed'
}

export function isUserImportResultRow(value: unknown): value is UserImportResultRow {
  if (!isPlainRecord(value)) {
    return false
  }
  return (
    typeof value['row_number'] === 'number' &&
    typeof value['username'] === 'string' &&
    typeof value['first_name'] === 'string' &&
    typeof value['last_name'] === 'string' &&
    typeof value['email'] === 'string' &&
    typeof value['role'] === 'string' &&
    isOptionalString(value['cohort']) &&
    isUserImportRowStatus(value['status']) &&
    isOptionalString(value['user_id']) &&
    typeof value['password_generated'] === 'boolean' &&
    isOptionalString(value['generated_password']) &&
    isOptionalString(value['error_code']) &&
    isOptionalString(value['message'])
  )
}

export function isUserImportExecuteResponse(value: unknown): value is UserImportExecuteResponse {
  if (!isPlainRecord(value)) {
    return false
  }
  return (
    typeof value['total_rows'] === 'number' &&
    typeof value['created_rows'] === 'number' &&
    typeof value['skipped_rows'] === 'number' &&
    typeof value['failed_rows'] === 'number' &&
    Array.isArray(value['rows']) &&
    value['rows'].every(isUserImportResultRow) &&
    typeof value['report_csv'] === 'string'
  )
}

/** Mirrors backend iam.MaxImportSize (2 MiB) and iam.MaxImportRows (1,000). */
export const MAX_IMPORT_FILE_BYTES = 2 * 1024 * 1024
export const MAX_IMPORT_ROWS = 1000

const UTF8_BOM = '\uFEFF'
const FORMULA_PREFIX_RE = /^[ ]*[=+\-@\t\r]/
const CSV_NEEDS_QUOTE_RE = /[",\r\n]/

const ACCEPTED_CSV_MIME_TYPES = new Set(['text/csv', 'application/csv', 'text/x-csv'])

export type CsvFileValidationError = 'empty' | 'too_large' | 'invalid_type'

/**
 * Neutralizes spreadsheet formula injection (OWASP CSV injection) by prefixing
 * cells starting with =, +, -, @, tab, or carriage return (even after leading
 * spaces) with a single apostrophe.
 */
export function safeCsvCell(value: string): string {
  if (value.length === 0) {
    return value
  }
  return FORMULA_PREFIX_RE.test(value) ? `'${value}` : value
}

/** Escapes a single CSV field per RFC 4180 after neutralizing formula prefixes. */
export function escapeCsvField(value: string): string {
  const safe = safeCsvCell(value)
  if (!CSV_NEEDS_QUOTE_RE.test(safe)) {
    return safe
  }
  return `"${safe.replaceAll('"', '""')}"`
}

function formatCsvLine(cells: readonly string[]): string {
  return cells.map(escapeCsvField).join(',')
}

/**
 * Generates the example bulk-import CSV template directly in the browser.
 * Includes UTF-8 BOM for spreadsheet compatibility and illustrates both empty
 * (auto-generated) and explicit passwords.
 */
export function buildImportTemplateCsv(): string {
  const rows: readonly (readonly string[])[] = [
    ['username', 'firstname', 'lastname', 'email', 'password', 'role', 'cohort'],
    ['ani.wijaya', 'Ani', 'Wijaya', 'ani.wijaya@example.edu', '', 'student', '2026-ipa-1'],
    ['budi.santoso', 'Budi', 'Santoso', 'budi.santoso@example.edu', 'ChangeMe123!', 'teacher', ''],
  ]
  return `${UTF8_BOM}${rows.map(formatCsvLine).join('\r\n')}\r\n`
}

/**
 * Builds a formula-injection-safe UTF-8 CSV report (with BOM) directly in
 * memory from the execute response rows, including one-time generated passwords.
 */
export function buildImportReportCsv(rows: readonly UserImportResultRow[]): string {
  const header = [
    'row_number',
    'username',
    'firstname',
    'lastname',
    'email',
    'role',
    'cohort',
    'status',
    'generated_password',
    'error_code',
    'message',
  ]
  const lines = [
    formatCsvLine(header),
    ...rows.map((row) =>
      formatCsvLine([
        String(row.row_number),
        row.username,
        row.first_name,
        row.last_name,
        row.email,
        row.role,
        row.cohort ?? '',
        row.status,
        row.generated_password ?? '',
        row.error_code ?? '',
        row.message ?? '',
      ]),
    ),
  ]
  return `${UTF8_BOM}${lines.join('\r\n')}\r\n`
}

/** Checks a chosen/dropped CSV file before uploading to the preview endpoint. */
export function validateCsvUploadFile(
  file: Pick<File, 'name' | 'size' | 'type'>,
): CsvFileValidationError | null {
  const lowerName = file.name.trim().toLowerCase()
  const lowerType = file.type.trim().toLowerCase()
  const hasCsvExtension = lowerName.endsWith('.csv')
  const hasCsvMime = ACCEPTED_CSV_MIME_TYPES.has(lowerType)

  if (!hasCsvExtension && !hasCsvMime) {
    return 'invalid_type'
  }
  if (file.size === 0) {
    return 'empty'
  }
  if (file.size > MAX_IMPORT_FILE_BYTES) {
    return 'too_large'
  }
  return null
}

/** Formats a byte length into a concise human-readable label. */
export function formatFileSize(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`
  }
  const kb = bytes / 1024
  if (kb < 1024) {
    return `${kb.toFixed(1)} KB`
  }
  return `${(kb / 1024).toFixed(2)} MB`
}

/** Returns a YYYY-MM-DD filename stamp in UTC for exported reports. */
export function reportDateStamp(now: Date = new Date()): string {
  return now.toISOString().slice(0, 10)
}

/** Triggers an in-memory UTF-8 CSV download and revokes the object URL afterwards. */
export function downloadCsvContent(content: string, filename: string): void {
  const blob = new Blob([content], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.rel = 'noopener'
  document.body.append(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 30_000)
}
