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
  429: 'Terlalu banyak percobaan. Tunggu sebentar lalu coba lagi.',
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
  'must be an http or https URL': 'Masukkan alamat lengkap yang diawali http:// atau https://.',
  'needs a file name': 'File harus memiliki nama.',
  'is empty': 'File kosong.',
  'must not be larger than 25 MiB': 'Ukuran file maksimal 25 MB.',
  'exactly one file is required': 'Pilih satu file.',
  'only one file can be submitted': 'Hanya satu file yang dapat dikumpulkan.',
  'is larger than this assignment allows': 'File melebihi batas ukuran tugas ini.',
  'this assignment accepts text only': 'Tugas ini hanya menerima jawaban teks.',
  'this assignment accepts a file only': 'Tugas ini hanya menerima file.',
  'write a text or attach a file': 'Tulis jawaban atau lampirkan file.',
  'must be between 0 and the maximum score': 'Nilai harus antara 0 dan nilai maksimal.',
  'must not have more than two decimals': 'Maksimal dua angka di belakang koma.',
  'must be above 0, at most 9999.99, with two decimals':
    'Isi angka di atas 0, maksimal 9999,99, dengan dua desimal.',
  'is lower than a score already given': 'Lebih rendah daripada nilai yang sudah diberikan.',
  'must be between 1 byte and 25 MiB': 'Batas ukuran harus antara 1 byte dan 25 MB.',
  'must not be before due_at': 'Tidak boleh lebih awal daripada tenggat.',
  // Quizzes and the question bank.
  'must not be before open_at': 'Tidak boleh lebih awal daripada waktu dibuka.',
  'must be between 1 and 100': 'Isi bilangan bulat dari 1 sampai 100.',
  'must be between 1 second and 365 days': 'Isi durasi antara 1 detik dan 365 hari.',
  'must be immediately, after_close or never': 'Pilih kapan hasil ditampilkan.',
  'must be between 0 and the points of the question':
    'Poin harus antara 0 dan poin maksimal soal.',
  'at most 20 tags': 'Maksimal 20 tag.',
  'each tag must have 1 to 50 characters': 'Setiap tag berisi 1 sampai 50 karakter.',
  'needs 2 to 50 options': 'Isi 2 sampai 50 opsi.',
  'every option needs a text': 'Setiap opsi harus berisi teks.',
  'ids must be unique': 'Setiap opsi harus unik.',
  'must be the id of one of the options': 'Tandai satu opsi sebagai jawaban benar.',
  'needs at least one option': 'Tandai minimal satu opsi benar.',
  'must list ids of the options': 'Jawaban benar harus berupa opsi yang ada.',
  'must not repeat an option': 'Satu opsi tercantum dua kali.',
  'lists a question twice': 'Satu soal tercantum dua kali.',
  'at most 500 questions': 'Maksimal 500 soal dalam satu kuis.',
  // Gradebook.
  'must be at most 200 characters': 'Maksimal 200 karakter.',
  'must be at most 20000 characters': 'Maksimal 20.000 karakter.',
  'must not be negative': 'Tidak boleh negatif.',
  'must be between 0 and 100, with two decimals': 'Isi angka 0 sampai 100, maksimal dua desimal.',
  'must be between 0 and 999.99, with two decimals':
    'Isi angka 0 sampai 999,99, maksimal dua desimal.',
  'must be between 0 and the maximum score, with two decimals':
    'Isi angka dari 0 sampai nilai maksimal, maksimal dua desimal.',
  'must not exceed the maximum score of the item': 'Tidak boleh melebihi nilai maksimal item.',
  'is not a category of this course': 'Kategori tidak ditemukan di kelas ini.',
  'follows the assignment or quiz and cannot be changed here':
    'Judul mengikuti tugas atau kuis dan tidak dapat diubah di sini.',
}

/**
 * Turns a failed request into form feedback. `byCode` and `byStatus` replace the
 * default message where the screen knows what the failure means.
 */
export function toFormError(
  error: unknown,
  byStatus: Readonly<Record<number, string>> = {},
  byCode: Readonly<Record<string, string>> = {},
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
    byCode[error.code] ??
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
