import { ApiError } from '../../../api/types.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import type { CourseRole, CourseStatus, CourseVisibility, EnrollmentStatus } from '../types.ts'

export const COURSE_STATUS: Readonly<
  Record<CourseStatus, { readonly label: string; readonly tone: StatusTone }>
> = {
  draft: { label: 'Draft', tone: 'warning' },
  published: { label: 'Published', tone: 'success' },
  archived: { label: 'Archived', tone: 'neutral' },
}

export const VISIBILITY_LABELS: Readonly<Record<CourseVisibility, string>> = {
  public: 'Publik',
  private: 'Privat',
}

export const ROLE_LABELS: Readonly<Record<CourseRole, string>> = {
  student: 'Peserta didik',
  teacher: 'Pengajar',
}

export const ENROLLMENT_STATUS: Readonly<
  Record<EnrollmentStatus, { readonly label: string; readonly tone: StatusTone }>
> = {
  active: { label: 'Aktif', tone: 'success' },
  suspended: { label: 'Ditangguhkan', tone: 'danger' },
  completed: { label: 'Selesai', tone: 'neutral' },
}

export function isCourseStatus(value: string | null): value is CourseStatus {
  return value !== null && Object.hasOwn(COURSE_STATUS, value)
}

export function isCourseRole(value: string): value is CourseRole {
  return Object.hasOwn(ROLE_LABELS, value)
}

export function isEnrollmentStatus(value: string): value is EnrollmentStatus {
  return Object.hasOwn(ENROLLMENT_STATUS, value)
}

const DATE_FORMATTER = new Intl.DateTimeFormat('id-ID', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})

export function formatDate(timestamp: string): string {
  const parsed = new Date(timestamp)
  return Number.isNaN(parsed.getTime()) ? timestamp : DATE_FORMATTER.format(parsed)
}

export interface FormError {
  readonly message: string
  readonly fields: Readonly<Record<string, string>>
}

export const NO_FIELD_ERRORS: Readonly<Record<string, string>> = Object.freeze({})

const STATUS_MESSAGES: Readonly<Record<number, string>> = {
  400: 'Periksa kembali isian Anda.',
  401: 'Sesi Anda berakhir. Silakan masuk lagi.',
  403: 'Anda tidak berwenang melakukan tindakan ini.',
  404: 'Data tidak ditemukan. Mungkin sudah dihapus.',
  409: 'Data bertabrakan dengan perubahan lain. Muat ulang lalu coba lagi.',
}

// The server's per-field messages are English fragments.
const FIELD_MESSAGES: Readonly<Record<string, string>> = {
  'is required': 'Wajib diisi.',
  'is too long': 'Terlalu panjang.',
  'is invalid': 'Isian tidak valid.',
  'is incorrect': 'Kunci pendaftaran salah. Periksa lagi atau minta kepada pengajar.',
  'is out of range': 'Angka di luar rentang yang diperbolehkan.',
  'contains invalid characters': 'Berisi karakter yang tidak diperbolehkan.',
  'unknown category': 'Kategori tidak ditemukan.',
  'unknown or inactive user': 'Pengguna tidak ditemukan atau nonaktif.',
  'must be letters and digits separated by single hyphens':
    'Gunakan huruf dan angka, dipisahkan satu tanda hubung.',
  'a category cannot be its own parent': 'Kategori tidak bisa menjadi induknya sendiri.',
  'a category cannot move below its own subcategory':
    'Kategori tidak bisa dipindah ke bawah subkategorinya.',
  'the category tree would be too deep': 'Susunan kategori menjadi terlalu dalam.',
}

/**
 * Turns a failed request into form feedback. `byStatus` replaces the default
 * message where the screen knows what the status means.
 */
export function toFormError(
  error: unknown,
  byStatus: Readonly<Record<number, string>> = {},
): FormError {
  if (!(error instanceof ApiError)) {
    return {
      message: 'Tidak dapat terhubung ke server. Periksa koneksi lalu coba lagi.',
      fields: NO_FIELD_ERRORS,
    }
  }
  const fields = Object.fromEntries(
    Object.entries(error.details ?? NO_FIELD_ERRORS).map(([field, text]) => [
      field,
      FIELD_MESSAGES[text] ?? text,
    ]),
  )
  const message =
    byStatus[error.status] ??
    STATUS_MESSAGES[error.status] ??
    'Server sedang bermasalah. Coba lagi sebentar lagi.'
  return { message, fields }
}

/** Moves focus to the first field the server or the form rejected. */
export function focusFirstInvalid(formId: string): void {
  window.requestAnimationFrame(() => {
    document.querySelector<HTMLElement>(`#${CSS.escape(formId)} [aria-invalid="true"]`)?.focus()
  })
}

export function slugify(name: string): string {
  return name
    .normalize('NFKD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 100)
    .replace(/-+$/, '')
}
