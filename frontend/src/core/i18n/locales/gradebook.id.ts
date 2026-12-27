export const gradebookIdMessages = {
  'gradebook.heading': 'Nilai',
  'gradebook.loading': 'Memuat nilai…',
  'gradebook.finalGrade': 'Nilai akhir',
  'gradebook.letterGrade': 'Huruf',
  'gradebook.source.assignment': 'Tugas',
  'gradebook.source.quiz': 'Kuis',
  'gradebook.source.lesson': 'Pelajaran',
  'gradebook.source.manual': 'Manual',

  // Student Gradebook
  'gradebook.student.uncategorized': 'Tanpa kategori',
  'gradebook.student.notCounted': 'tidak dihitung',
  'gradebook.student.notCountedCap': 'Tidak dihitung',
  'gradebook.student.weightNote': 'bobot {weight}',
  'gradebook.student.gradedAt': 'Dinilai',
  'gradebook.student.overridden': 'Disesuaikan pengajar',
  'gradebook.student.feedback': 'Umpan balik',
  'gradebook.student.notGraded': 'Belum dinilai',
  'gradebook.student.formulaCategory':
    'Nilai akhir adalah rata-rata berbobot kategori, dari item yang sudah dinilai.',
  'gradebook.student.formulaItem': 'Nilai akhir adalah rata-rata berbobot item yang sudah dinilai.',
  'gradebook.student.ungradedNote': 'Item yang belum dinilai tidak dihitung sebagai nol.',
  'gradebook.student.gradedRatio': '{graded} dari {total} item sudah dinilai.',
  'gradebook.student.empty':
    'Belum ada nilai di kelas ini. Nilai tugas, kuis, dan pelajaran muncul di sini setelah dinilai.',
  'gradebook.student.caption': 'Rincian nilai per kategori dan item',
  'gradebook.student.colItem': 'Item',
  'gradebook.student.colScore': 'Skor',
  'gradebook.student.colPercent': 'Persen',
  'gradebook.student.colWeight': 'Bobot',
  'gradebook.student.colContribution': 'Kontribusi',
  'gradebook.student.footnote':
    'Bobot adalah porsi tiap nilai dalam nilai akhir, dihitung dari yang sudah dinilai. Kontribusi adalah poin persentase yang disumbangkannya; jumlahnya sama dengan nilai akhir.',
  'gradebook.student.err403': 'Nilai hanya tersedia bagi peserta aktif kelas ini.',
  'gradebook.student.err404': 'Kelas tidak ditemukan.',

  // Teacher Gradebook
  'gradebook.teacher.exporting': 'Mengekspor…',
  'gradebook.teacher.exportCsv': 'Ekspor CSV',
  'gradebook.teacher.exportForbidden': 'Anda tidak berwenang mengekspor nilai kelas ini.',
  'gradebook.teacher.maxShort': 'maks {score}',
  'gradebook.teacher.shareShort': 'porsi {percent}%',
  'gradebook.teacher.hiddenShort': 'tersembunyi',
  'gradebook.teacher.cellNotGraded': 'belum dinilai',
  'gradebook.teacher.cellScoreOf': '{score} dari {max}',
  'gradebook.teacher.cellOverridden': 'disesuaikan',
  'gradebook.teacher.cellHasFeedback': 'ada umpan balik',
  'gradebook.teacher.summaryStudents': 'peserta aktif,',
  'gradebook.teacher.summaryItems': 'item nilai. Nilai akhir dihitung dari bobot',
  'gradebook.teacher.summaryByCategory': 'kategori',
  'gradebook.teacher.summaryByItem': 'item',
  'gradebook.teacher.summaryTail': '; item yang belum dinilai tidak dihitung.',
  'gradebook.teacher.manageSettings': 'Atur kategori & item',
  'gradebook.teacher.caption': 'Matriks nilai: satu baris per peserta, satu kolom per item nilai',
  'gradebook.teacher.colStudent': 'Peserta',
  'gradebook.teacher.colFinal': 'Akhir (%)',
  'gradebook.teacher.colLetter': 'Huruf',
  'gradebook.teacher.emptyStudents':
    'Belum ada peserta aktif. Nilai muncul di sini setelah peserta terdaftar.',
  'gradebook.teacher.emptyItemsBase':
    'Belum ada item nilai. Tugas, kuis, dan pelajaran muncul di sini setelah dibuat',
  'gradebook.teacher.emptyItemsManageHint':
    '; item manual dapat ditambahkan lewat Atur kategori & item.',
  'gradebook.teacher.legendOverridden': 'Disesuaikan pengajar',
  'gradebook.teacher.legendFeedback': 'Ada umpan balik',
  'gradebook.teacher.legendUngraded': '— Belum dinilai',
  'gradebook.teacher.legendClickHint': 'Pilih sel untuk mengubah nilai atau umpan balik.',
  'gradebook.teacher.forbidden': 'Anda tidak berwenang melihat nilai kelas ini.',

  // Entry Override Page
  'gradebook.entry.titleManual': 'Nilai & Umpan Balik',
  'gradebook.entry.titleOverride': 'Sesuaikan Nilai & Umpan Balik',
  'gradebook.entry.desc': '{item} untuk {student}',
  'gradebook.entry.forbidden': 'Anda tidak berwenang mengubah nilai kelas ini.',
  'gradebook.entry.notFound':
    'Peserta atau item nilai tidak ditemukan. Mungkin sudah dihapus atau tidak lagi aktif di kelas ini.',
  'gradebook.entry.sourceScoreLabel': 'Nilai dari {source}',
  'gradebook.entry.overriddenAt': 'Disesuaikan',
  'gradebook.entry.scoreLabelManual': 'Nilai ({range})',
  'gradebook.entry.scoreLabelOverride': 'Nilai pengganti ({range})',
  'gradebook.entry.hintManual': 'Kosongkan untuk menghapus nilai.',
  'gradebook.entry.hintOverride':
    'Kosongkan untuk memakai nilai dari tugas, kuis, atau pelajaran. Nilai pengganti tidak berubah saat dinilai ulang.',
  'gradebook.entry.scoreRangeError': 'Isi angka dari 0 sampai {max}, maksimal dua desimal.',

  // Settings Page
  'gradebook.settings.title': 'Atur Kategori & Item Nilai',
  'gradebook.settings.desc':
    'Setiap baris disimpan sendiri. Nilai akhir dihitung ulang setelah disimpan.',
  'gradebook.settings.err403': 'Anda tidak berwenang mengatur nilai kelas ini.',
  'gradebook.settings.err404': 'Data ini sudah dihapus. Muat ulang halaman ini.',
  'gradebook.settings.errSourced':
    'Item dari tugas, kuis, atau pelajaran hilang sendiri saat aktivitasnya dihapus.',
  'gradebook.settings.required': 'Wajib diisi.',
  'gradebook.settings.maxChars': 'Maksimal {max} karakter.',
  'gradebook.settings.rangeAbove': 'Isi angka di atas {min} sampai {max}, maksimal dua desimal.',
  'gradebook.settings.rangeFrom': 'Isi angka dari {min} sampai {max}, maksimal dua desimal.',
  'gradebook.settings.categoriesTitle': 'Kategori & bobot',
  'gradebook.settings.categoriesDesc':
    'Bila ada kategori berbobot di atas 0, nilai akhir adalah rata-rata berbobot kategori dan item di luar kategori berbobot tidak dihitung. Bobot dibandingkan satu sama lain, jadi jumlahnya tidak harus 100.',
  'gradebook.settings.colName': 'Nama',
  'gradebook.settings.colWeight': 'Bobot',
  'gradebook.settings.colShare': 'Porsi',
  'gradebook.settings.catNameAria': 'Nama kategori',
  'gradebook.settings.catWeightAria': 'Bobot {name}',
  'gradebook.settings.catDeleteAria': 'Hapus kategori {name}',
  'gradebook.settings.catDeleteConfirmMsg':
    'Hapus kategori “{name}”? Item di dalamnya tetap ada, tanpa kategori.',
  'gradebook.settings.catDeleteConfirmBtn': 'Hapus kategori',
  'gradebook.settings.totalWeight': 'Jumlah bobot',
  'gradebook.settings.totalWeightZeroHint':
    '. Tanpa kategori berbobot, nilai akhir dihitung dari bobot item.',
  'gradebook.settings.newCategoryLabel': 'Kategori baru',
  'gradebook.settings.newCategoryPlaceholder': 'Masukkan nama kategori…',
  'gradebook.settings.adding': 'Menambah…',
  'gradebook.settings.add': 'Tambah',
  'gradebook.settings.itemsTitle': 'Item nilai',
  'gradebook.settings.itemsDesc':
    'Tugas, kuis, dan pelajaran masuk sendiri saat dibuat atau dinilai. Urutan di sini adalah urutan kolom matriks dan rincian nilai peserta.',
  'gradebook.settings.emptyItems': 'Belum ada item nilai.',
  'gradebook.settings.itemTitleAria': 'Judul item',
  'gradebook.settings.followsActivity': ', judul mengikuti aktivitasnya',
  'gradebook.settings.moveUpAria': 'Naikkan {title}',
  'gradebook.settings.moveDownAria': 'Turunkan {title}',
  'gradebook.settings.deleteItemAria': 'Hapus {title}',
  'gradebook.settings.categoryLabel': 'Kategori',
  'gradebook.settings.maxScoreLabel': 'Nilai maks',
  'gradebook.settings.rescaleHint': 'Nilai yang sudah ada diskalakan ke nilai maksimal yang baru.',
  'gradebook.settings.hideFromStudents': 'Sembunyikan dari peserta',
  'gradebook.settings.hideHint': 'Item tersembunyi tidak dihitung dalam nilai akhir.',
  'gradebook.settings.undo': 'Urungkan',
  'gradebook.settings.deleteItemConfirmMsg': 'Hapus “{title}” beserta semua nilainya?',
  'gradebook.settings.deleteItemConfirmBtn': 'Hapus item',
  'gradebook.settings.newItemLabel': 'Item manual baru',
  'gradebook.settings.newItemHint':
    'Untuk komponen nilai manual di luar tugas, kuis, dan pelajaran.',
  'gradebook.settings.newItemPlaceholder': 'Masukkan nama item nilai…',
  'gradebook.settings.addItem': 'Tambah item',
} as const

export type GradebookTranslationKey = keyof typeof gradebookIdMessages
export type GradebookTranslationDictionary = Readonly<Record<GradebookTranslationKey, string>>
