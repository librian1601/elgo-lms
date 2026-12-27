export const completionIdMessages = {
  // Course Workspace tab & progress bar
  'course.tabProgress': 'Laporan Progres',
  'course.loadingProgress': 'Memuat laporan progres…',
  'completion.progressAria': 'Progres penyelesaian kelas',
  'completion.progressSummary': '{completed} dari {total} selesai · {percent}%',
  'completion.progressHeading': 'Progres belajar Anda',
  'completion.progressAllDone': 'Seluruh aktivitas terlacak telah selesai.',

  // Activity row states
  'completion.markDone': 'Tandai selesai',
  'completion.markedDone': 'Selesai',
  'completion.markDoneAria': 'Tandai {title} selesai',
  'completion.markIncompleteAria': 'Batalkan tanda selesai untuk {title}',
  'completion.autoDone': 'Selesai otomatis',
  'completion.conditionPrefix': 'Syarat:',
  'completion.condView': 'Lihat materi',
  'completion.condSubmit': 'Kumpulkan / kirim respons',
  'completion.condGrade': 'Terima nilai',
  'completion.condMinGrade': 'Nilai minimal {min}%',
  'completion.lockedBadge': 'Terkunci',
  'completion.lockedRequirement': 'Selesaikan terlebih dahulu:',
  'completion.prereqCountOne': '1 prasyarat',
  'completion.prereqCountMany': '{count} prasyarat',
  'completion.toggleError': 'Gagal memperbarui status penyelesaian.',

  // Locked detail screen (403 prerequisite_not_met)
  'completion.lockedPageTitle': 'Aktivitas ini masih terkunci',
  'completion.lockedPageBody':
    'Anda perlu menyelesaikan aktivitas prasyarat berikut sebelum dapat membuka materi ini.',
  'completion.lockedPageListLabel': 'Prasyarat yang belum selesai',
  'completion.lockedOpenPrereq': 'Buka aktivitas',

  // Authoring form section (ActivityCreatePage, ActivityEditPage, QuizEditPage)
  'completion.form.sectionTitle': 'Penyelesaian & Prasyarat',
  'completion.form.sectionSummaryNone': 'Tidak dilacak · tanpa prasyarat',
  'completion.form.sectionSummaryManual': 'Manual oleh peserta',
  'completion.form.sectionSummaryAuto': 'Otomatis',
  'completion.form.sectionSummaryWithPrereqs': '{mode} · {count} prasyarat',
  'completion.form.modeLegend': 'Pelacakan penyelesaian aktivitas',
  'completion.form.modeNoneLabel': 'Tidak dilacak',
  'completion.form.modeNoneHint': 'Aktivitas ini tidak dihitung dalam progres penyelesaian kelas.',
  'completion.form.modeManualLabel': 'Manual oleh peserta',
  'completion.form.modeManualHint': 'Peserta dapat menandai aktivitas ini selesai secara mandiri.',
  'completion.form.modeAutoLabel': 'Otomatis saat kondisi terpenuhi',
  'completion.form.modeAutoHint':
    'Sistem menandai selesai otomatis setelah peserta memenuhi syarat yang dipilih.',
  'completion.form.conditionsLegend': 'Kondisi penyelesaian otomatis',
  'completion.form.requireView': 'Peserta harus membuka / melihat aktivitas ini',
  'completion.form.requireSubmit':
    'Peserta harus mengumpulkan tugas, kuis, pilihan, kiriman forum, umpan balik, entri glosarium, catatan, suntingan wiki, karya/penilaian lokakarya, entri basis data, membuka semua halaman paket konten, atau menyelesaikan pelajaran, paket SCORM, atau konten H5P',
  'completion.form.requireGrade': 'Peserta harus menerima nilai',
  'completion.form.minGradeLabel': 'Nilai minimal (%) (opsional)',
  'completion.form.minGradeHint': 'Kosongkan bila nilai berapa pun dianggap memenuhi syarat (0–100).',
  'completion.form.prereqsTitle': 'Aktivitas prasyarat (opsional)',
  'completion.form.prereqsHint':
    'Peserta wajib menyelesaikan seluruh aktivitas yang dipilih sebelum dapat mengakses aktivitas ini.',
  'completion.form.prereqsEmpty': 'Belum ada aktivitas lain di kelas ini yang dapat dijadikan prasyarat.',
  'completion.form.errAutoConditionRequired': 'Pilih minimal satu kondisi untuk penyelesaian otomatis.',
  'completion.form.errMinGradeRange': 'Nilai minimal harus antara 0 hingga 100.',
  'completion.form.errPrereqCycle':
    'Prasyarat ditolak karena membentuk ketergantungan melingkar dengan aktivitas lain.',
  'completion.form.errSaveFailed':
    'Aktivitas tersimpan, tetapi pengaturan penyelesaian atau prasyarat gagal disimpan.',

  // Instructor Progress Report tab
  'completion.report.title': 'Laporan Progres Penyelesaian',
  'completion.report.subtitle':
    'Pantau capaian penyelesaian aktivitas yang dilacak oleh seluruh peserta aktif kelas ini.',
  'completion.report.disabledTitle': 'Pelacakan penyelesaian belum diaktifkan',
  'completion.report.disabledBody':
    'Aktifkan pelacakan penyelesaian di Pengaturan Kelas agar progres peserta mulai dicatat.',
  'completion.report.noActivitiesTitle': 'Belum ada aktivitas yang dilacak',
  'completion.report.noActivitiesBody':
    'Atur mode penyelesaian manual atau otomatis pada aktivitas kelas agar muncul di laporan ini.',
  'completion.report.noStudents': 'Belum ada peserta didik aktif di kelas ini.',
  'completion.report.searchPlaceholder': 'Cari nama atau nama pengguna peserta…',
  'completion.report.noSearchMatch': 'Tidak ada peserta yang cocok dengan “{query}”.',
  'completion.report.colStudent': 'Peserta',
  'completion.report.colProgress': 'Progres',
  'completion.report.summaryStudents': 'Total peserta',
  'completion.report.summaryTracked': 'Aktivitas dilacak',
  'completion.report.summaryAverage': 'Rata-rata progres',
  'completion.report.summaryFullyDone': 'Selesai 100%',
  'completion.report.statusDoneAria': '{student} selesai pada {activity}',
  'completion.report.statusIncompleteAria': '{student} belum selesai pada {activity}',
  'completion.report.loadError': 'Gagal memuat laporan progres kelas.',

  // Background Jobs & Async Worker UI
  'jobs.sectionTitle': 'Antrean Background Worker (Redis)',
  'jobs.sectionDesc':
    'Status pekerjaan asinkron tahan-restart untuk impor massal, sinkronisasi cohort besar, dan pembersihan berkas yatim.',
  'jobs.countQueued': 'Dalam antrean',
  'jobs.countRunning': 'Sedang berjalan',
  'jobs.countCompleted': 'Selesai',
  'jobs.countFailed': 'Gagal',
  'jobs.colType': 'Jenis pekerjaan',
  'jobs.colStatus': 'Status',
  'jobs.colAttempts': 'Percobaan',
  'jobs.colUpdated': 'Diperbarui',
  'jobs.statusQueued': 'Antre',
  'jobs.statusRunning': 'Berjalan',
  'jobs.statusCompleted': 'Selesai',
  'jobs.statusFailed': 'Gagal',
  'jobs.typeUserImport': 'Impor Pengguna CSV',
  'jobs.typeCohortSync': 'Sinkronisasi Cohort',
  'jobs.typeOrphanCleanup': 'Pembersihan Berkas Yatim',
  'jobs.empty': 'Belum ada riwayat pekerjaan latar belakang.',
  'jobs.loadError': 'Gagal memuat daftar pekerjaan worker.',

  // Async mode on User Import Page
  'users.import.asyncToggleLabel': 'Proses di latar belakang (Redis Worker)',
  'users.import.asyncToggleHint':
    'Disarankan untuk berkas besar agar tidak menunggu permintaan sinkron. Demi keamanan, kata sandi acak tidak disimpan di riwayat pekerjaan latar belakang.',
  'users.import.asyncEnqueued': 'Pekerjaan impor masuk antrean latar belakang.',
  'users.import.asyncPolling': 'Memproses impor di worker ({status})…',
  'users.import.asyncCompletedTitle': 'Impor latar belakang selesai',
  'users.import.asyncCompletedDesc':
    'Worker selesai memproses {total} baris ({created} dibuat, {skipped} dilewati, {failed} gagal).',
  'users.import.asyncFailedTitle': 'Impor latar belakang gagal',
  'users.import.asyncJobId': 'ID Pekerjaan: {id}',
} as const
