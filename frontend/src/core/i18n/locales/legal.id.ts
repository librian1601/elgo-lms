/** Public legal pages (/privacy, /terms) and Site Administration legal editor. */
export const legalIdMessages = {
  'legal.linksAria': 'Tautan halaman legal',
  'legal.privacyLabel': 'Kebijakan Privasi',
  'legal.termsLabel': 'Syarat Layanan',
  'legal.loading': 'Memuat dokumen…',
  'legal.loadError': 'Dokumen legal tidak dapat dimuat.',
  'legal.lastUpdated': 'Terakhir diperbarui {date}',

  'admin.legal.title': 'Halaman Legal',
  'admin.legal.description':
    'Kelola Kebijakan Privasi dan Syarat Layanan yang ditampilkan pada halaman publik serta formulir masuk dan pendaftaran.',
  'admin.legal.loading': 'Memuat halaman legal…',
  'admin.legal.loadError': 'Halaman legal tidak dapat dimuat.',
  'admin.legal.saved': 'Halaman legal berhasil disimpan.',
  'admin.legal.validationError': 'Periksa judul dan isi pada kedua bahasa sebelum menyimpan.',
  'admin.legal.documentTabsAria': 'Pilih dokumen legal',
  'admin.legal.languageTabsAria': 'Pilih bahasa dokumen',
  'admin.legal.langId': 'Bahasa Indonesia',
  'admin.legal.langEn': 'English',
  'admin.legal.openPublicPage': 'Buka halaman publik',
  'admin.legal.titleIdLabel': 'Judul (Bahasa Indonesia)',
  'admin.legal.titleEnLabel': 'Judul (English)',
  'admin.legal.contentIdLabel': 'Isi dokumen (Bahasa Indonesia)',
  'admin.legal.contentEnLabel': 'Isi dokumen (English)',
  'admin.legal.contentPlaceholder': 'Tulis isi kebijakan atau syarat layanan di sini…',
  'admin.legal.sanitizeHint':
    'Konten HTML disanitasi otomatis di server saat disimpan untuk mencegah skrip berbahaya.',
  'admin.legal.errTitleRequired': 'Judul dokumen wajib diisi.',
  'admin.legal.errTitleTooLong': 'Judul maksimal 200 karakter.',
  'admin.legal.errContentRequired': 'Isi dokumen tidak boleh kosong.',
} as const

export type LegalTranslationKey = keyof typeof legalIdMessages
export type LegalTranslationDictionary = Readonly<Record<LegalTranslationKey, string>>
