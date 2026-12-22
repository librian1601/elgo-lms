/** Site Administration navigation: sidebar sections, their pages, and tabs. */
export const adminNavIdMessages = {
  'admin.section.general.title': 'Umum',
  'admin.section.general.description':
    'Bahasa antarmuka serta pengumuman dan agenda yang tampil di portal.',
  'admin.section.appearance.title': 'Tampilan',
  'admin.section.appearance.description': 'Identitas visual institusi di seluruh antarmuka.',
  'admin.section.users.title': 'Pengguna',
  'admin.section.users.description': 'Akun, peran, dan pengelompokan pengguna.',
  'admin.section.courses.title': 'Kelas',
  'admin.section.courses.description': 'Struktur kategori yang menaungi seluruh kelas.',
  'admin.section.system.title': 'Sistem',
  'admin.section.system.description':
    'Kondisi layanan, item yang dihapus, dan ruang penyimpanan.',

  'admin.page.language.description':
    'Tentukan bahasa bawaan institusi dan kelola paket bahasa antarmuka.',
  'admin.page.portal.description':
    'Terbitkan pengumuman resmi dan agenda akademik di beranda dan kalender portal.',
  'admin.page.theme.description': 'Sesuaikan warna, huruf, logo, dan bentuk sudut antarmuka.',
  'admin.page.users.description': 'Tambah, impor, dan sunting akun, lalu atur perannya.',
  'admin.page.cohorts.description':
    'Kelompokkan pengguna agar dapat didaftarkan ke kelas secara bersamaan.',
  'admin.page.categories.description': 'Susun kategori dan subkategori tempat kelas berada.',
  'admin.page.status.description':
    'Pantau layanan inti, node yang aktif, dan antrean pekerjaan latar belakang.',
  'admin.page.trash.description':
    'Pulihkan atau hapus permanen item yang dihapus, dan bersihkan file yatim.',

  'admin.navInstitutionLanguage': 'Bahasa Institusi',
  'admin.page.partsAria': 'Bagian dari {page}',
} as const

export type AdminNavTranslationKey = keyof typeof adminNavIdMessages
export type AdminNavTranslationDictionary = Readonly<Record<AdminNavTranslationKey, string>>
