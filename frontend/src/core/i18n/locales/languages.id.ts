export const languagesIdMessages = {
  'admin.navLanguages': 'Bahasa',
  'admin.general.manageLanguagesLink': 'Kelola paket bahasa',

  'admin.languages.title': 'Paket Bahasa',
  'admin.languages.subtitle':
    'Kelola bahasa antarmuka dinamis, unduh template JSON atau teks baru (delta) untuk diterjemahkan dengan AI, lalu impor langsung tanpa membangun ulang server.',
  'admin.languages.catalogInfo': '{count} teks antarmuka pada katalog sistem saat ini',
  'admin.languages.importAction': 'Impor Bahasa (.json)',
  'admin.languages.loading': 'Memuat daftar paket bahasa…',
  'admin.languages.loadError': 'Gagal memuat daftar paket bahasa.',
  'admin.languages.colLanguage': 'Bahasa',
  'admin.languages.colDirection': 'Arah',
  'admin.languages.colCoverage': 'Cakupan terjemahan',
  'admin.languages.colStatus': 'Status',
  'admin.languages.colActions': 'Aksi',
  'admin.languages.builtinBadge': 'Bawaan',
  'admin.languages.defaultBadge': 'Default situs',
  'admin.languages.directionLtr': 'LTR',
  'admin.languages.directionRtl': 'RTL',
  'admin.languages.coverageRatio': '{translated} / {total} · {percent}%',
  'admin.languages.coverageComplete': 'Lengkap · 100%',
  'admin.languages.missingKeysNote': '{count} teks baru belum diterjemahkan',
  'admin.languages.downloadTemplate': 'Unduh Template JSON',
  'admin.languages.downloadDelta': 'Unduh Teks Baru (Delta)',
  'admin.languages.downloadFull': 'Unduh JSON Penuh',
  'admin.languages.deltaUpToDate': 'Semua teks pada katalog terbaru sudah diterjemahkan untuk bahasa ini.',
  'admin.languages.enableAction': 'Aktifkan',
  'admin.languages.disableAction': 'Nonaktifkan',
  'admin.languages.deleteAction': 'Hapus',
  'admin.languages.toggleDefaultTooltip': 'Bahasa default situs tidak dapat dinonaktifkan.',
  'admin.languages.deleteDefaultTooltip': 'Bahasa default situs tidak dapat dihapus.',
  'admin.languages.toggleSuccessEnabled': 'Bahasa "{name}" berhasil diaktifkan.',
  'admin.languages.toggleSuccessDisabled': 'Bahasa "{name}" berhasil dinonaktifkan.',
  'admin.languages.deleteSuccess': 'Paket bahasa "{name}" berhasil dihapus.',
  'admin.languages.downloadSuccess': 'Berkas "{filename}" berhasil diunduh.',
  'admin.languages.actionError': 'Gagal memproses perubahan paket bahasa.',
  'admin.languages.conflictDefaultError':
    'Bahasa ini sedang dipakai sebagai default situs. Ubah bahasa default di Pengaturan Umum terlebih dahulu.',
  'admin.languages.deleteDialogTitle': 'Hapus paket bahasa?',
  'admin.languages.deleteDialogBody':
    'Paket bahasa "{name}" ({code}) akan dihapus permanen. Pengguna atau kelas yang sebelumnya memilih bahasa ini akan otomatis kembali ke bahasa default situs.',
  'admin.languages.deleteConfirm': 'Hapus bahasa',

  'admin.languages.import.title': 'Impor Paket Bahasa',
  'admin.languages.import.desc':
    'Unggah berkas JSON hasil terjemahan (template penuh maupun delta teks baru). Placeholder {variabel} divalidasi otomatis sebelum disimpan.',
  'admin.languages.import.backToList': 'Kembali ke Paket Bahasa',
  'admin.languages.import.guideTitle': 'Panduan cepat terjemahan dengan AI',
  'admin.languages.import.guideStep1':
    'Unduh Template JSON (atau Delta Teks Baru untuk memperbarui bahasa yang sudah ada).',
  'admin.languages.import.guideStep2':
    'Salin instruksi prompt AI di bawah lalu lampirkan berkas JSON ke asisten AI pilihan Anda.',
  'admin.languages.import.guideStep3':
    'Unggah JSON hasil terjemahan di sini, periksa pratinjau cakupan & peringatan placeholder, lalu simpan.',
  'admin.languages.import.copyPrompt': 'Salin instruksi prompt untuk AI',
  'admin.languages.import.promptCopied': 'Instruksi prompt berhasil disalin',
  'admin.languages.import.downloadTemplateId': 'Template Indonesia (id)',
  'admin.languages.import.downloadTemplateEn': 'Template English (en)',

  'admin.languages.import.fileSection': 'Berkas JSON terjemahan',
  'admin.languages.import.fileLabel': 'Berkas paket bahasa (.json)',
  'admin.languages.import.filePrompt': 'Seret berkas JSON paket bahasa ke sini, atau pilih berkas.',
  'admin.languages.import.fileChoose': 'Pilih berkas .json',
  'admin.languages.import.fileHint': 'Format JSON UTF-8, maksimal 2 MiB dan 10.000 key.',
  'admin.languages.import.selectedFile': 'Berkas dipilih: {name} ({size})',
  'admin.languages.import.chooseAnother': 'Pilih berkas lain',

  'admin.languages.import.errTooLarge': 'Ukuran berkas melebihi batas 2 MiB.',
  'admin.languages.import.errInvalidJson': 'Berkas bukan JSON yang valid. Pastikan keluaran AI hanya berisi JSON murni.',
  'admin.languages.import.errMissingMessages': 'Objek "messages" tidak ditemukan pada berkas JSON.',
  'admin.languages.import.errTooManyKeys': 'Jumlah key melebihi batas maksimal 10.000 key per paket.',
  'admin.languages.import.errNonString':
    'Semua nilai di "messages" wajib berupa teks (string). Key bermasalah: {keys}.',
  'admin.languages.import.errNoValidKeys':
    'Tidak ada key terjemahan valid yang tersisa untuk diimpor.',
  'admin.languages.import.errInvalidCode':
    'Kode bahasa harus huruf kecil BCP-47 (2–3 huruf dengan subtag regional opsional: ar, ja, zh-cn).',
  'admin.languages.import.errBuiltinCode':
    'Kode bawaan "id" dan "en" tidak dapat ditimpa. Gunakan kode bahasa lain.',
  'admin.languages.import.errNameRequired': 'Nama bahasa (Inggris/umum) wajib diisi.',
  'admin.languages.import.errNativeNameRequired': 'Nama asli bahasa wajib diisi.',
  'admin.languages.import.errInvalidBcp47': 'Tag BCP-47 tidak valid (format: id-ID, en-US, ar-SA).',
  'admin.languages.import.saveError': 'Gagal menyimpan paket bahasa.',

  'admin.languages.import.metaSection': 'Metadata & mode impor',
  'admin.languages.import.codeLabel': 'Kode bahasa (BCP-47 lowercase)',
  'admin.languages.import.codePlaceholder': 'ar, ja, zh-cn',
  'admin.languages.import.codeHint': 'Kode ISO/BCP-47 (ar, ja, zh-cn). Bahasa Arab, Ibrani, Persia, dan Urdu otomatis RTL.',
  'admin.languages.import.nameLabel': 'Nama bahasa (umum)',
  'admin.languages.import.namePlaceholder': 'Masukkan nama bahasa…',
  'admin.languages.import.nativeNameLabel': 'Nama asli bahasa',
  'admin.languages.import.nativeNamePlaceholder': 'Masukkan nama asli bahasa…',
  'admin.languages.import.bcp47Label': 'Tag BCP-47 (Intl format tanggal/angka)',
  'admin.languages.import.bcp47Placeholder': 'ar-SA, ja-JP, id-ID',
  'admin.languages.import.dirLabel': 'Arah teks antarmuka',
  'admin.languages.import.dirLtr': 'Kiri ke kanan (LTR)',
  'admin.languages.import.dirRtl': 'Kanan ke kiri (RTL)',
  'admin.languages.import.modeLegend': 'Mode penyimpanan terjemahan',
  'admin.languages.import.modeMerge': 'Gabungkan dengan yang ada (Merge)',
  'admin.languages.import.modeMergeHint':
    'Menambahkan atau memperbarui key dari berkas ini tanpa menghapus terjemahan lama. Cocok untuk impor delta teks baru.',
  'admin.languages.import.modeReplace': 'Ganti seluruhnya (Replace)',
  'admin.languages.import.modeReplaceHint':
    'Mengganti seluruh isi terjemahan paket bahasa ini dengan isi berkas yang diunggah.',
  'admin.languages.import.enableLabel': 'Langsung aktifkan bahasa ini untuk pengguna & kelas',

  'admin.languages.import.previewSection': 'Pratinjau & validasi hasil terjemahan',
  'admin.languages.import.metricCoverage': 'Cakupan',
  'admin.languages.import.metricTranslated': 'Diterjemahkan',
  'admin.languages.import.metricMissing': 'Belum ada (fallback ID)',
  'admin.languages.import.metricUnknown': 'Key asing diabaikan',
  'admin.languages.import.metricPlaceholderErrors': 'Placeholder bermasalah',
  'admin.languages.import.placeholderWarningTitle':
    'Ditemukan {count} key dengan placeholder {variabel} yang hilang atau berubah',
  'admin.languages.import.placeholderWarningBody':
    'AI terkadang ikut menerjemahkan nama variabel di dalam tanda kurung kurawal ({...}). Periksa daftar di bawah atau centang opsi lewati agar tampilan tidak rusak.',
  'admin.languages.import.skipBrokenLabel':
    'Lewati key dengan placeholder rusak saat impor (disarankan — key tersebut akan jatuh aman ke teks bawaan)',
  'admin.languages.import.colKey': 'Key',
  'admin.languages.import.colExpected': 'Placeholder asli',
  'admin.languages.import.colFound': 'Di berkas impor',
  'admin.languages.import.colTranslation': 'Cuplikan terjemahan',
  'admin.languages.import.submitAction': 'Impor & Simpan Bahasa',
  'admin.languages.import.submitting': 'Menyimpan paket bahasa…',
  'admin.languages.import.keysToSend': '{count} key siap disimpan ({mode})',
} as const

export type LanguagesTranslationKey = keyof typeof languagesIdMessages
export type LanguagesTranslationDictionary = Readonly<Record<LanguagesTranslationKey, string>>
