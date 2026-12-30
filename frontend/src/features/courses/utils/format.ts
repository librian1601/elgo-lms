import { ApiError } from '../../../api/types.ts'
import type { SiteLocale } from '../../../api/types.ts'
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

export function getCourseStatusMeta(
  status: CourseStatus,
  locale: SiteLocale = 'id',
): { readonly label: string; readonly tone: StatusTone } {
  const idLabels: Readonly<Record<CourseStatus, string>> = {
    draft: 'Draf',
    published: 'Terbit',
    archived: 'Arsip',
  }
  const enLabels: Readonly<Record<CourseStatus, string>> = {
    draft: 'Draft',
    published: 'Published',
    archived: 'Archived',
  }
  return {
    label: locale === 'en' ? enLabels[status] : idLabels[status],
    tone: COURSE_STATUS[status].tone,
  }
}

export function getVisibilityLabel(visibility: CourseVisibility, locale: SiteLocale = 'id'): string {
  if (locale === 'en') {
    return visibility === 'public' ? 'Public' : 'Private'
  }
  return VISIBILITY_LABELS[visibility]
}

export function getCourseRoleLabel(role: CourseRole, locale: SiteLocale = 'id'): string {
  if (locale === 'en') {
    return role === 'teacher' ? 'Teacher' : 'Student'
  }
  return ROLE_LABELS[role]
}

export function getEnrollmentStatusMeta(
  status: EnrollmentStatus,
  locale: SiteLocale = 'id',
): { readonly label: string; readonly tone: StatusTone } {
  if (locale === 'en') {
    const enLabels: Readonly<Record<EnrollmentStatus, string>> = {
      active: 'Active',
      suspended: 'Suspended',
      completed: 'Completed',
    }
    return { label: enLabels[status], tone: ENROLLMENT_STATUS[status].tone }
  }
  return ENROLLMENT_STATUS[status]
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

const DATE_FORMATTERS = new Map<string, Intl.DateTimeFormat>()

function getDateFormatter(locale: SiteLocale): Intl.DateTimeFormat {
  const tag = locale === 'id' ? 'id-ID' : locale === 'en' ? 'en-US' : locale
  let formatter = DATE_FORMATTERS.get(tag)
  if (formatter === undefined) {
    const options: Intl.DateTimeFormatOptions = {
      day: 'numeric',
      month: 'short',
      year: 'numeric',
    }
    try {
      formatter = new Intl.DateTimeFormat(tag, options)
    } catch {
      formatter = new Intl.DateTimeFormat('id-ID', options)
    }
    DATE_FORMATTERS.set(tag, formatter)
  }
  return formatter
}

export function formatDate(timestamp: string, locale: SiteLocale = 'id'): string {
  const parsed = new Date(timestamp)
  return Number.isNaN(parsed.getTime()) ? timestamp : getDateFormatter(locale).format(parsed)
}

export interface FormError {
  readonly message: string
  readonly fields: Readonly<Record<string, string>>
}

export const NO_FIELD_ERRORS: Readonly<Record<string, string>> = Object.freeze({})

const STATUS_MESSAGES_ID: Readonly<Record<number, string>> = {
  400: 'Periksa kembali isian Anda.',
  401: 'Sesi Anda berakhir. Silakan masuk lagi.',
  403: 'Anda tidak berwenang melakukan tindakan ini.',
  404: 'Data tidak ditemukan. Mungkin sudah dihapus.',
  409: 'Data bertabrakan dengan perubahan lain. Muat ulang lalu coba lagi.',
  429: 'Terlalu banyak percobaan. Tunggu sebentar lalu coba lagi.',
}

const STATUS_MESSAGES_EN: Readonly<Record<number, string>> = {
  400: 'Please review the highlighted fields.',
  401: 'Your session has expired. Please sign in again.',
  403: 'You do not have permission to perform this action.',
  404: 'Record not found. It may have been deleted.',
  409: 'This change conflicts with another update. Reload and try again.',
  429: 'Too many requests. Wait a moment and try again.',
}

// The server's per-field messages are English fragments.
const FIELD_MESSAGES_ID: Readonly<Record<string, string>> = {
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
  'must have 1 to 200 characters': 'Isi 1 sampai 200 karakter.',
  'must be between 0 and 9999.99, with two decimals':
    'Isi angka 0 sampai 9999,99, maksimal dua desimal.',
  'must not be above max_score': 'Tidak boleh di atas nilai maksimal.',
  'at most 50 sub-tests': 'Maksimal 50 sub-tes per kuis.',
  'the sub-tests must not add up to more than 9999.99':
    'Jumlah nilai maksimal semua sub-tes tidak boleh lebih dari 9999,99.',
  'is lower than a score already given': 'Lebih rendah daripada nilai yang sudah diberikan.',
  'must be between 1 byte and 25 MiB': 'Batas ukuran harus antara 1 byte dan 25 MB.',
  'must not be before due_at': 'Tidak boleh lebih awal daripada tenggat.',
  'must not be before open_at': 'Tidak boleh lebih awal daripada waktu dibuka.',
  'must be between 1 and 100': 'Isi bilangan bulat dari 1 sampai 100.',
  'must be between 1 second and 365 days': 'Isi durasi antara 1 detik dan 365 hari.',
  'must be immediately, after_close or never': 'Pilih kapan hasil ditampilkan.',
  'must be highest, average, first or last': 'Pilih metode penilaian yang tersedia.',
  'must be between 1 and 500': 'Isi bilangan bulat dari 1 sampai 500.',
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
  'follows the assignment, quiz or lesson and cannot be changed here':
    'Judul mengikuti tugas, kuis, atau pelajaran dan tidak dapat diubah di sini.',
  // Accounts and profiles
  'must be a valid email address': 'Masukkan alamat email yang valid.',
  'must be 8-128 characters': 'Isi 8 sampai 128 karakter.',
  'must be 3-64 letters, digits, dots, underscores or hyphens':
    'Gunakan 3–64 huruf, angka, titik, garis bawah, atau tanda hubung.',
  'unknown role': 'Peran tidak ditemukan.',
  'must be one line of at most 40 characters': 'Satu baris, maksimal 40 karakter.',
  'must be one line of at most 100 characters': 'Satu baris, maksimal 100 karakter.',
  'must be one line of at most 120 characters': 'Satu baris, maksimal 120 karakter.',
  'must be one line of at most 255 characters': 'Satu baris, maksimal 255 karakter.',
  'must differ from the current password': 'Harus berbeda dari kata sandi saat ini.',
  'must be manual, email, oauth2 or nologin; other methods are not configured':
    'Pilih akun manual, pendaftaran mandiri, OAuth 2, atau tanpa login; metode lain belum dikonfigurasi.',
  'needs a new password for an account that signs in with Google':
    'Akun ini masuk dengan Google. Isi kata sandi baru dulu agar pengguna dapat menggantinya.',
  'must be course_participants, hidden or everyone': 'Pilih salah satu opsi visibilitas email.',
  'must be an ISO 3166-1 alpha-2 country code': 'Pilih negara dari daftar.',
  'must be an IANA time zone such as Asia/Jakarta, or UTC': 'Pilih zona waktu dari daftar.',
  'must be id or en': 'Pilih bahasa dari daftar.',
  'must be an active site language': 'Pilih bahasa aktif dari daftar.',
  'must be an enabled language code': 'Pilih bahasa aktif dari daftar.',
  'must be a valid language code': 'Format kode bahasa tidak valid.',
  'each interest must be one line of at most 50 characters':
    'Setiap minat berisi satu baris, maksimal 50 karakter.',
  'must list at most 50 interests': 'Maksimal 50 minat.',
  'must not be empty': 'File kosong.',
  'must not be larger than 2 MiB': 'Ukuran foto maksimal 2 MB.',
  'must be a PNG, JPEG, or WebP image': 'Gunakan gambar PNG, JPEG, atau WebP.',
  'is not a valid PNG image': 'Berkas PNG rusak atau tidak valid.',
  'is not a valid JPEG image': 'Berkas JPEG rusak atau tidak valid.',
  'is not a valid WEBP image': 'Berkas WebP rusak atau tidak valid.',
  'has no pixels': 'Gambar tidak berisi piksel.',
  'must not be wider or taller than 4096 pixels': 'Lebar dan tinggi gambar maksimal 4096 piksel.',
  // Course settings & tags
  'must be after start_date': 'Tanggal selesai harus setelah tanggal mulai.',
  'must be topics, weekly or single_activity': 'Pilih format topik, mingguan, atau aktivitas tunggal.',
  'must be collapsed or invisible': 'Pilih tampilan bagian tersembunyi.',
  'must be all_sections or one_section_per_page': 'Pilih tata letak bagian kelas.',
  'must be empty, id or en': 'Pilih bahasa yang didukung atau biarkan mengikuti situs.',
  'must be empty or an enabled language code': 'Pilih bahasa aktif yang tersedia atau biarkan mengikuti situs.',
  'must be between 0 and 10': 'Isi bilangan bulat antara 0 sampai 10.',
  'must be none, separate or visible': 'Pilih mode grup yang tersedia.',
  'each tag must be one line of at most 50 characters':
    'Setiap tag berisi satu baris, maksimal 50 karakter.',
  'must list at most 30 tags': 'Maksimal 30 tag per kelas.',
  // Registration and email settings
  'must be an address of an allowed domain': 'Gunakan alamat email dari domain yang diizinkan.',
  'must be a host name or an IP address': 'Isi nama host atau alamat IP, tanpa http:// dan tanpa port.',
  'must be between 1 and 65535': 'Isi nomor port dari 1 sampai 65535.',
  'must be starttls, tls or none': 'Pilih jenis enkripsi dari daftar.',
  'cannot be set and cleared at once': 'Nilai rahasia tidak dapat diganti dan dihapus sekaligus.',
  'must be closed, open or approval': 'Pilih salah satu mode pendaftaran.',
  'each domain must look like example.org': 'Tulis domain saja, misalnya example.org.',
  'must list at most 100 domains': 'Maksimal 100 domain.',
  'must be at most 500 characters': 'Maksimal 500 karakter.',
  'must be approved, pending or rejected': 'Pilih status persetujuan dari daftar.',
  // Feedback surveys
  'must be after open_at': 'Waktu tutup harus lebih lambat daripada waktu buka.',
  'contains an unknown or repeated option': 'Opsi ini sudah berubah. Pilih lagi.',
  'does not match the kind of the question': 'Jenis pertanyaan ini sudah berubah. Jawab lagi.',
  // Sticky Notes & Wiki
  'must be between 1 and 200': 'Isi bilangan bulat antara 1 sampai 200.',
  'must be neutral, accent, info, success or warning': 'Pilih warna aksen kolom yang tersedia.',
  'must be at least 1': 'Nomor versi minimal 1.',
  // Lessons
  'must be between 1 and 1000': 'Isi bilangan bulat antara 1 sampai 1000.',
  'must be between 0 and 1000, with two decimals':
    'Isi poin 0 sampai 1000, maksimal dua desimal.',
  'must be at most 20': 'Maksimal 20 tombol atau jawaban per halaman.',
  'must be between 2 and 10 choices': 'Isi 2 sampai 10 pilihan jawaban.',
  'must have a correct choice': 'Tandai minimal satu jawaban benar.',
  'must be two choices, exactly one of them correct':
    'Isi dua pilihan dan tandai tepat satu sebagai jawaban benar.',
  'must have an answer': 'Tambahkan minimal satu jawaban.',
  'must not repeat an answer': 'Ada jawaban yang sama. Hapus salah satunya.',
  'is not a page of this lesson': 'Halaman tujuan sudah tidak ada. Pilih halaman lain.',
  'has an id that is not a branch of the page':
    'Halaman ini sudah berubah di tempat lain. Muat ulang lalu coba lagi.',
  // Workshop
  'must be above 0 and at most 9999.99, with up to two decimals':
    'Isi angka di atas 0 sampai 9999,99, maksimal dua desimal.',
  'must be above 0 and at most 999.99, with up to two decimals':
    'Isi angka di atas 0 sampai 999,99, maksimal dua desimal.',
  'must be between 0 and the maximum score, with up to two decimals':
    'Isi angka dari 0 sampai nilai maksimal, maksimal dua desimal.',
  'must be between 1 and 20': 'Isi bilangan bulat antara 1 sampai 20.',
  'must be after submission_start_at': 'Batas akhir pengumpulan harus lebih lambat daripada waktu mulai.',
  'must be after assessment_start_at': 'Batas akhir penilaian harus lebih lambat daripada waktu mulai.',
  'must be setup, submission, assessment, grading, or closed': 'Pilih fase lokakarya yang tersedia.',
  // Database
  'must include at least one option': 'Tambahkan minimal satu opsi.',
  'must include at most 100 options': 'Maksimal 100 opsi per field.',
  'options must not be empty': 'Opsi tidak boleh kosong.',
  'each option must be at most 200 characters': 'Setiap opsi maksimal 200 karakter.',
  'must be a valid YYYY-MM-DD date': 'Gunakan tanggal yang valid (YYYY-MM-DD).',
  'contains an unknown option': 'Opsi yang dipilih sudah berubah. Pilih ulang.',
  'exceeds the course upload limit': 'Ukuran berkas melebihi batas unggahan kelas.',
  'is not one of the allowed values': 'Pilih salah satu nilai yang tersedia.',
  'must be a path of the portal, an #anchor or an http(s) address':
    'Isi dengan halaman portal, #anchor, atau alamat http(s).',
  'must be an uploaded image or an https address':
    'Isi dengan alamat gambar yang diawali https://.',
  'must be the address of a YouTube or Vimeo video': 'Isi dengan alamat video YouTube atau Vimeo.',
  'must show at least one part': 'Tampilkan sedikitnya satu bagian.',
  'must show at least one widget': 'Tampilkan sedikitnya satu widget.',
  'must not be larger than 5 MiB': 'Ukuran file maksimal 5 MB.',
}

const FIELD_MESSAGES_EN: Readonly<Record<string, string>> = {
  'is required': 'This field is required.',
  'is too long': 'Value is too long.',
  'is invalid': 'Invalid value.',
  'is incorrect': 'Incorrect enrolment key. Check again or ask your instructor.',
  'is out of range': 'Number is outside the allowed range.',
  'contains invalid characters': 'Contains disallowed characters.',
  'unknown category': 'Category not found.',
  'unknown or inactive user': 'User not found or inactive.',
  'must be letters and digits separated by single hyphens':
    'Use letters and digits separated by single hyphens.',
  'a category cannot be its own parent': 'A category cannot be its own parent.',
  'a category cannot move below its own subcategory':
    'A category cannot move under its own subcategory.',
  'the category tree would be too deep': 'The category hierarchy would become too deep.',
  'must be an http or https URL': 'Enter a full URL starting with http:// or https://.',
  'needs a file name': 'File must have a name.',
  'is empty': 'File is empty.',
  'must not be larger than 25 MiB': 'Maximum file size is 25 MB.',
  'exactly one file is required': 'Select one file.',
  'only one file can be submitted': 'Only one file can be submitted.',
  'is larger than this assignment allows': 'File exceeds the assignment size limit.',
  'this assignment accepts text only': 'This assignment accepts text only.',
  'this assignment accepts a file only': 'This assignment accepts a file only.',
  'write a text or attach a file': 'Write a text response or attach a file.',
  'must be between 0 and the maximum score': 'Score must be between 0 and the maximum score.',
  'must not have more than two decimals': 'Use at most two decimal places.',
  'must be above 0, at most 9999.99, with two decimals':
    'Enter a number above 0, up to 9999.99, with at most two decimals.',
  'must have 1 to 200 characters': 'Enter 1 to 200 characters.',
  'must be between 0 and 9999.99, with two decimals':
    'Enter a number from 0 to 9999.99, with at most two decimals.',
  'must not be above max_score': 'Cannot be above the maximum score.',
  'at most 50 sub-tests': 'A quiz takes at most 50 sub-tests.',
  'the sub-tests must not add up to more than 9999.99':
    'The maximum scores of all sub-tests cannot add up to more than 9999.99.',
  'is lower than a score already given': 'Lower than a score already recorded.',
  'must be between 1 byte and 25 MiB': 'Size limit must be between 1 byte and 25 MB.',
  'must not be before due_at': 'Cannot be earlier than the due date.',
  'must not be before open_at': 'Cannot be earlier than the opening time.',
  'must be between 1 and 100': 'Enter a whole number between 1 and 100.',
  'must be between 1 second and 365 days': 'Enter a duration between 1 second and 365 days.',
  'must be immediately, after_close or never': 'Choose when results are shown.',
  'must be highest, average, first or last': 'Choose a supported grading method.',
  'must be between 1 and 500': 'Enter a whole number between 1 and 500.',
  'must be between 0 and the points of the question':
    'Points must be between 0 and the question maximum.',
  'at most 20 tags': 'At most 20 tags.',
  'each tag must have 1 to 50 characters': 'Each tag must be 1 to 50 characters.',
  'needs 2 to 50 options': 'Provide between 2 and 50 options.',
  'every option needs a text': 'Every option must contain text.',
  'ids must be unique': 'Option identifiers must be unique.',
  'must be the id of one of the options': 'Mark one option as the correct answer.',
  'needs at least one option': 'Mark at least one correct option.',
  'must list ids of the options': 'Correct answers must match existing options.',
  'must not repeat an option': 'An option is listed more than once.',
  'lists a question twice': 'A question is listed more than once.',
  'at most 500 questions': 'At most 500 questions per quiz.',
  'must be at most 200 characters': 'At most 200 characters.',
  'must be at most 20000 characters': 'At most 20,000 characters.',
  'must not be negative': 'Cannot be negative.',
  'must be between 0 and 100, with two decimals':
    'Enter a number from 0 to 100 with at most two decimals.',
  'must be between 0 and 999.99, with two decimals':
    'Enter a number from 0 to 999.99 with at most two decimals.',
  'must be between 0 and the maximum score, with two decimals':
    'Enter a number from 0 to the maximum score with at most two decimals.',
  'must not exceed the maximum score of the item': 'Cannot exceed the item maximum score.',
  'is not a category of this course': 'Category not found in this course.',
  'follows the assignment, quiz or lesson and cannot be changed here':
    'Title follows the linked assignment, quiz or lesson and cannot be edited here.',
  // Accounts and profiles
  'must be a valid email address': 'Enter a valid email address.',
  'must be 8-128 characters': 'Use 8 to 128 characters.',
  'must be 3-64 letters, digits, dots, underscores or hyphens':
    'Use 3–64 letters, digits, dots, underscores or hyphens.',
  'unknown role': 'Role not found.',
  'must be one line of at most 40 characters': 'One line, at most 40 characters.',
  'must be one line of at most 100 characters': 'One line, at most 100 characters.',
  'must be one line of at most 120 characters': 'One line, at most 120 characters.',
  'must be one line of at most 255 characters': 'One line, at most 255 characters.',
  'must differ from the current password': 'Must differ from the current password.',
  'must be manual, email, oauth2 or nologin; other methods are not configured':
    'Choose manual accounts, self-registration, OAuth 2 or no login; other methods are not configured.',
  'needs a new password for an account that signs in with Google':
    'This account signs in with Google. Enter a new password first, so the user has one to change.',
  'must be course_participants, hidden or everyone': 'Choose one of the email visibility options.',
  'must be an ISO 3166-1 alpha-2 country code': 'Choose a country from the list.',
  'must be an IANA time zone such as Asia/Jakarta, or UTC': 'Choose a time zone from the list.',
  'must be id or en': 'Choose a language from the list.',
  'must be an active site language': 'Choose an active language from the list.',
  'must be an enabled language code': 'Choose an active language from the list.',
  'must be a valid language code': 'Enter a valid language code.',
  'each interest must be one line of at most 50 characters':
    'Each interest is one line of at most 50 characters.',
  'must list at most 50 interests': 'At most 50 interests.',
  'must not be empty': 'The file is empty.',
  'must not be larger than 2 MiB': 'The picture must be at most 2 MB.',
  'must be a PNG, JPEG, or WebP image': 'Use a PNG, JPEG or WebP image.',
  'is not a valid PNG image': 'The PNG file is damaged or invalid.',
  'is not a valid JPEG image': 'The JPEG file is damaged or invalid.',
  'is not a valid WEBP image': 'The WebP file is damaged or invalid.',
  'has no pixels': 'The image has no pixels.',
  'must not be wider or taller than 4096 pixels': 'The image must be at most 4096 pixels wide and tall.',
  // Course settings & tags
  'must be after start_date': 'End date must be after the start date.',
  'must be topics, weekly or single_activity': 'Choose Topics, Weekly, or Single activity format.',
  'must be collapsed or invisible': 'Choose how hidden sections are displayed.',
  'must be all_sections or one_section_per_page': 'Choose a valid course layout.',
  'must be empty, id or en': 'Choose a supported language or leave it unforced.',
  'must be empty or an enabled language code': 'Choose an active language or leave it unforced.',
  'must be between 0 and 10': 'Enter a whole number between 0 and 10.',
  'must be none, separate or visible': 'Choose a valid group mode.',
  'each tag must be one line of at most 50 characters':
    'Each tag is one line of at most 50 characters.',
  'must list at most 30 tags': 'At most 30 tags per course.',
  // Registration and email settings
  'must be an address of an allowed domain': 'Use an email address of an allowed domain.',
  'must be a host name or an IP address': 'Enter a host name or IP address, without http:// or a port.',
  'must be between 1 and 65535': 'Enter a port number from 1 to 65535.',
  'must be starttls, tls or none': 'Choose an encryption from the list.',
  'cannot be set and cleared at once': 'A secret cannot be replaced and removed at once.',
  'must be closed, open or approval': 'Choose one of the registration modes.',
  'each domain must look like example.org': 'Enter the domain only, such as example.org.',
  'must list at most 100 domains': 'At most 100 domains.',
  'must be at most 500 characters': 'At most 500 characters.',
  'must be approved, pending or rejected': 'Choose an approval status from the list.',
  // Feedback surveys
  'must be after open_at': 'Closing time must be later than opening time.',
  'contains an unknown or repeated option': 'The options have changed. Select again.',
  'does not match the kind of the question': 'The kind of question has changed. Answer again.',
  // Sticky Notes & Wiki
  'must be between 1 and 200': 'Enter a whole number between 1 and 200.',
  'must be neutral, accent, info, success or warning': 'Choose a supported column accent tone.',
  'must be at least 1': 'Version number must be at least 1.',
  // Lessons
  'must be between 1 and 1000': 'Enter a whole number between 1 and 1000.',
  'must be between 0 and 1000, with two decimals':
    'Enter points from 0 to 1000, with at most two decimals.',
  'must be at most 20': 'At most 20 buttons or answers per page.',
  'must be between 2 and 10 choices': 'Provide between 2 and 10 choices.',
  'must have a correct choice': 'Mark at least one correct answer.',
  'must be two choices, exactly one of them correct':
    'Provide two choices and mark exactly one of them as correct.',
  'must have an answer': 'Add at least one answer.',
  'must not repeat an answer': 'Two answers are the same. Remove one of them.',
  'is not a page of this lesson': 'The target page no longer exists. Choose another page.',
  'has an id that is not a branch of the page':
    'This page was changed elsewhere. Reload it and try again.',
  // Workshop
  'must be above 0 and at most 9999.99, with up to two decimals':
    'Enter a number above 0 up to 9999.99, with up to two decimals.',
  'must be above 0 and at most 999.99, with up to two decimals':
    'Enter a number above 0 up to 999.99, with up to two decimals.',
  'must be between 0 and the maximum score, with up to two decimals':
    'Enter a number from 0 to the maximum score, with up to two decimals.',
  'must be between 1 and 20': 'Enter a whole number between 1 and 20.',
  'must be after submission_start_at': 'Submission deadline must be after the start time.',
  'must be after assessment_start_at': 'Assessment deadline must be after the start time.',
  'must be setup, submission, assessment, grading, or closed': 'Choose a valid workshop phase.',
  // Database
  'must include at least one option': 'Provide at least one option.',
  'must include at most 100 options': 'At most 100 options per field.',
  'options must not be empty': 'Options cannot be empty.',
  'each option must be at most 200 characters': 'Each option must be at most 200 characters.',
  'must be a valid YYYY-MM-DD date': 'Enter a valid date (YYYY-MM-DD).',
  'contains an unknown option': 'The selected option is no longer available. Choose again.',
  'exceeds the course upload limit': 'File exceeds the course upload limit.',
  'is not one of the allowed values': 'Choose one of the available values.',
  'must be a path of the portal, an #anchor or an http(s) address':
    'Enter a portal page, an #anchor, or an http(s) address.',
  'must be an uploaded image or an https address':
    'Enter an image address that starts with https://.',
  'must be the address of a YouTube or Vimeo video':
    'Enter the address of a YouTube or Vimeo video.',
  'must show at least one part': 'Show at least one part.',
  'must show at least one widget': 'Show at least one widget.',
  'must not be larger than 5 MiB': 'The file can be at most 5 MB.',
}

function activeDocumentLocale(): SiteLocale {
  if (typeof document !== 'undefined' && document.documentElement.lang === 'en') {
    return 'en'
  }
  return 'id'
}

/** `fetch` rejects with a TypeError when it gets no answer, and a DOMException when cut off. */
function isConnectionFailure(error: unknown): boolean {
  return (
    error instanceof TypeError ||
    (error instanceof DOMException && ['AbortError', 'TimeoutError'].includes(error.name))
  )
}

/**
 * Turns a failed request into form feedback. `byCode` and `byStatus` replace the
 * default message where the screen knows what the failure means. Any other error
 * is a fault of the app itself and is not blamed on the connection.
 */
export function toFormError(
  error: unknown,
  byStatus: Readonly<Record<number, string>> = {},
  byCode: Readonly<Record<string, string>> = {},
  locale: SiteLocale = activeDocumentLocale(),
): FormError {
  if (isConnectionFailure(error)) {
    return {
      message:
        locale === 'en'
          ? 'Unable to connect to the server. Check your connection and try again.'
          : 'Tidak dapat terhubung ke server. Periksa koneksi lalu coba lagi.',
      fields: NO_FIELD_ERRORS,
    }
  }
  if (!(error instanceof ApiError)) {
    return {
      message:
        locale === 'en'
          ? 'Something went wrong in the app. Try again, and contact your administrator if it keeps happening.'
          : 'Terjadi kesalahan tak terduga di aplikasi. Coba lagi, dan hubungi administrator jika terus berulang.',
      fields: NO_FIELD_ERRORS,
    }
  }
  const fieldTable = locale === 'en' ? FIELD_MESSAGES_EN : FIELD_MESSAGES_ID
  const statusTable = locale === 'en' ? STATUS_MESSAGES_EN : STATUS_MESSAGES_ID
  const fields = Object.fromEntries(
    Object.entries(error.details ?? NO_FIELD_ERRORS).map(([field, text]) => [
      field,
      fieldTable[text] ?? text,
    ]),
  )
  const message =
    byCode[error.code] ??
    byStatus[error.status] ??
    statusTable[error.status] ??
    (locale === 'en'
      ? 'The server encountered an error. Please try again shortly.'
      : 'Server sedang bermasalah. Coba lagi sebentar lagi.')
  return { message, fields }
}

/** Moves focus to the first field the server or the form rejected. */
export function focusFirstInvalid(formId: string): void {
  window.requestAnimationFrame(() => {
    document.querySelector<HTMLElement>(`#${CSS.escape(formId)} [aria-invalid="true"]`)?.focus()
  })
}

/** Shows a failure where it can be seen: the first rejected field, else the notice. */
export function revealFormError(formId: string): void {
  focusFirstInvalid(formId)
  window.requestAnimationFrame(() => {
    const form = document.getElementById(formId)
    if (form?.querySelector('[aria-invalid="true"]') === null) {
      form.querySelector<HTMLElement>('[data-form-error]')?.scrollIntoView({ block: 'center' })
    }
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
