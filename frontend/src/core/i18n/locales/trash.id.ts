export const trashIdMessages = {
  'admin.navTrash': 'Sampah & Penyimpanan',

  'admin.trash.shortcutTitle': 'Sampah & Penyimpanan',
  'admin.trash.shortcutBody':
    'Pulihkan kursus, bagian, aktivitas, kategori, dan akun yang terhapus, hapus permanen untuk membebaskan ruang, dan bersihkan file yatim.',
  'admin.trash.shortcutAction': 'Buka Sampah & Penyimpanan',

  'admin.trash.title': 'Sampah & Penyimpanan',
  'admin.trash.subtitle':
    'Item yang dihapus menunggu di sini beserta filenya. Pulihkan bila keliru, atau hapus permanen untuk membebaskan ruang penyimpanan.',

  'admin.trash.metricItems': 'Item di sampah',
  'admin.trash.metricReclaimable': 'Ruang yang dapat dibebaskan',
  'admin.trash.metricReclaimableHint':
    'Perkiraan dari ukuran file yang tercatat; gambar sampul dan foto profil tidak ikut dihitung.',
  'admin.trash.metricRetention': 'Penghapusan otomatis',
  'admin.trash.retentionOff': 'Nonaktif — hanya manual',
  'admin.trash.retentionOn': 'Setelah {days} hari',

  'admin.trash.retentionTitle': 'Retensi sampah',
  'admin.trash.retentionHint':
    'Item yang berada di sampah lebih lama dari batas ini dihapus permanen secara otomatis setiap jam. Item yang masih dipakai data lain dilewati.',
  'admin.trash.retentionLabel': 'Hapus permanen otomatis',
  'admin.trash.retentionPresetOff': 'Nonaktif',
  'admin.trash.retentionPresetDays': '{days} hari',
  'admin.trash.retentionCustom': 'Kustom: {days} hari',
  'admin.trash.retentionSave': 'Simpan',
  'admin.trash.retentionSaved': 'Retensi sampah disimpan.',
  'admin.trash.retentionUpdatedAt': 'Terakhir diubah {date}',

  'admin.trash.cleanupTitle': 'File yatim di penyimpanan',
  'admin.trash.cleanupHint':
    'Menghapus file yang tidak lagi dirujuk data mana pun, misalnya sisa unggahan yang gagal. File item di sampah tetap aman, begitu pula file yang baru diunggah.',
  'admin.trash.cleanupAction': 'Bersihkan File Yatim Sekarang',
  'admin.trash.cleanupQueued': 'Menunggu giliran di antrean…',
  'admin.trash.cleanupRunning': 'Sedang membersihkan…',
  'admin.trash.cleanupDone': 'Pembersihan selesai',
  'admin.trash.cleanupFailed': 'Pembersihan gagal: {message}',
  'admin.trash.cleanupSummary':
    '{scanned} file diperiksa · {deleted} dihapus ({bytes}) · {recent} terlalu baru · {failed} gagal dihapus',

  'admin.trash.filterLabel': 'Saring menurut tipe',
  'admin.trash.filterAll': 'Semua',
  'admin.trash.typeCourse': 'Kursus',
  'admin.trash.typeSection': 'Bagian',
  'admin.trash.typeActivity': 'Aktivitas',
  'admin.trash.typeCategory': 'Kategori',
  'admin.trash.typeUser': 'Pengguna',
  'admin.trash.searchLabel': 'Cari di sampah',
  'admin.trash.searchPlaceholder': 'Cari nama, kode, atau email…',
  'admin.trash.emptyAction': 'Kosongkan Sampah',

  'admin.trash.colName': 'Nama & Detail',
  'admin.trash.colType': 'Tipe',
  'admin.trash.colParent': 'Konteks/Induk',
  'admin.trash.colDeletedAt': 'Tanggal Dihapus',
  'admin.trash.colSize': 'Estimasi Ukuran',
  'admin.trash.colActions': 'Aksi',
  'admin.trash.restoreAction': 'Pulihkan',
  'admin.trash.purgeAction': 'Hapus Permanen',
  'admin.trash.loading': 'Memuat isi sampah…',
  'admin.trash.loadError': 'Gagal memuat isi sampah.',
  'admin.trash.emptyState': 'Sampah kosong. Item yang dihapus akan muncul di sini.',
  'admin.trash.noMatches': 'Tidak ada item yang cocok dengan pencarian atau filter ini.',
  'admin.trash.pageInfo': '{from}–{to} dari {total}',
  'admin.trash.restored': '“{title}” dipulihkan.',
  'admin.trash.purged': '“{title}” dihapus permanen; {bytes} dibebaskan.',

  'admin.trash.purgeDialogTitle': 'Hapus permanen?',
  'admin.trash.purgeDialogBody':
    '“{title}” beserta seluruh isinya dan file tersimpannya akan dihapus selamanya. Tindakan ini tidak dapat dibatalkan.',
  'admin.trash.purgeDialogFiles': 'Perkiraan ruang yang dibebaskan: {bytes}',

  'admin.trash.emptyDialogTitle': 'Kosongkan sampah?',
  'admin.trash.emptyDialogBody':
    '{count} item dan file tersimpannya akan dihapus selamanya. Item yang masih dipakai data lain dilewati dan tetap di sampah.',
  'admin.trash.emptyDialogScope': 'Hanya item bertipe {type}.',
  'admin.trash.emptyConfirmLabel': 'Ketik {word} untuk mengonfirmasi',
  'admin.trash.emptyConfirmWord': 'KOSONGKAN',
  'admin.trash.emptyRunning': 'Mengosongkan sampah…',
  'admin.trash.emptyResult':
    '{purged} item dihapus permanen, {skipped} dilewati, {bytes} dibebaskan.',
  'admin.trash.emptySkippedTitle': 'Item yang dilewati',
  'admin.trash.emptySkippedMore': 'dan {count} item lainnya.',

  'admin.trash.error.parentDeleted':
    'Induknya masih di sampah. Pulihkan induknya terlebih dahulu.',
  'admin.trash.error.codeConflict': 'Kode kursus ini sudah dipakai kursus aktif lain.',
  'admin.trash.error.slugConflict': 'Slug kategori ini sudah dipakai kategori aktif lain.',
  'admin.trash.error.emailConflict': 'Email akun ini sudah dipakai akun aktif lain.',
  'admin.trash.error.usernameConflict': 'Username akun ini sudah dipakai akun aktif lain.',
  'admin.trash.error.entityInUse':
    'Masih dipakai data lain (misalnya kursus, aktivitas, atau soal yang dibuatnya), sehingga belum dapat dihapus permanen.',
  'admin.trash.error.purgeFailed': 'Terjadi kesalahan saat menghapus permanen item ini.',
  'admin.trash.error.notFound': 'Item ini sudah tidak ada di sampah.',
  'admin.trash.error.cleanupUnavailable':
    'Driver penyimpanan ini tidak mendukung pembersihan file yatim.',
  'admin.trash.error.generic': 'Tindakan gagal. Silakan coba lagi.',
} as const

export type TrashTranslationKey = keyof typeof trashIdMessages
export type TrashTranslationDictionary = Readonly<Record<TrashTranslationKey, string>>
