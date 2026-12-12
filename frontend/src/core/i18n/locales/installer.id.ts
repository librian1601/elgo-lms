// Web installer (/install), shown while the backend runs in Setup Mode.
export const installerIdMessages = {
  'install.documentTitle': 'Instalasi elgo-lms',
  'install.brandTagline': 'Asisten instalasi',
  'install.checkingServer': 'Memeriksa status server…',
  'install.unreachableTitle': 'Server tidak dapat dihubungi',
  'install.unreachableBody':
    'Pastikan backend elgo-lms berjalan dan dapat dijangkau dari browser ini, lalu coba lagi.',
  'install.stepsAria': 'Tahapan instalasi',
  'install.stepCounter': 'Langkah {current} dari {total}',
  'install.stepCompleted': 'selesai',
  'install.stepCurrent': 'langkah saat ini',
  'install.back': 'Kembali',
  'install.next': 'Lanjut',

  'install.step.welcome': 'Bahasa & token',
  'install.step.connections': 'Basis data & layanan',
  'install.step.institution': 'Institusi & tema',
  'install.step.admin': 'Administrator',
  'install.step.review': 'Ringkasan & pasang',

  // Step 1: language and setup token
  'install.welcome.title': 'Selamat datang di elgo-lms',
  'install.welcome.subtitle':
    'Asisten ini menyiapkan basis data, identitas institusi, dan akun administrator pertama Anda. Tidak ada yang disimpan sebelum langkah terakhir.',
  'install.welcome.languageLegend': 'Bahasa instalasi',
  'install.welcome.languageHint':
    'Menjadi bahasa seluruh portal; dapat diubah kapan saja di Administrasi Situs.',
  'install.welcome.tokenLabel': 'Token setup',
  'install.welcome.tokenHint':
    'Salin dari log terminal server, pada baris “Setup token” di banner “elgo-lms is not installed yet”. Bila server dijalankan dengan ELGO_SETUP_TOKEN, masukkan nilai tersebut.',
  'install.welcome.tokenRequired': 'Masukkan token setup.',
  'install.welcome.verify': 'Verifikasi & Lanjut',
  'install.welcome.verifying': 'Memverifikasi…',
  'install.welcome.restartNote': 'Server membuat token baru setiap kali dimulai ulang.',

  // Step 2: database, Redis and storage
  'install.connections.title': 'Basis data, Redis & penyimpanan',
  'install.connections.subtitle':
    'Hubungkan elgo-lms ke layanan yang sudah Anda siapkan. Kata sandi hanya disimpan di memori halaman ini.',
  'install.db.title': 'PostgreSQL',
  'install.db.description': 'Versi 16 atau lebih baru, dengan basis data yang masih kosong.',
  'install.db.useEnv': 'Gunakan konfigurasi environment server (DATABASE_URL)',
  'install.db.useEnvHint':
    'Server sudah memiliki DATABASE_URL. Nilainya tidak pernah ditampilkan dan tidak ditulis ulang ke elgo.yaml.',
  'install.db.host': 'Host',
  'install.db.port': 'Port',
  'install.db.database': 'Nama basis data',
  'install.db.user': 'Pengguna',
  'install.db.password': 'Kata sandi',
  'install.db.passwordHint': 'Kosongkan bila server tidak memerlukannya.',
  'install.db.sslMode': 'Mode SSL',
  'install.db.sslHint':
    '“prefer” cocok untuk server lokal; gunakan “verify-full” untuk layanan basis data terkelola.',
  'install.redis.title': 'Redis',
  'install.redis.description': 'Cache izin, pembatas percobaan masuk, dan siaran ujian realtime.',
  'install.redis.useEnv': 'Gunakan konfigurasi environment server (REDIS_URL / REDIS_ADDR)',
  'install.redis.useEnvHint':
    'Server sudah memiliki alamat Redis. Nilainya tidak pernah ditampilkan dan tidak ditulis ulang ke elgo.yaml.',
  'install.redis.addr': 'Alamat (host:port)',
  'install.redis.db': 'Nomor DB',
  'install.redis.password': 'Kata sandi',
  'install.redis.passwordHint': 'Kosongkan bila Redis tidak memakai kata sandi.',
  'install.storage.title': 'Penyimpanan berkas',
  'install.storage.description': 'Tempat logo, materi, dan berkas tugas disimpan.',
  'install.storage.driver': 'Jenis penyimpanan',
  'install.storage.local': 'Disk lokal',
  'install.storage.localHint': 'Folder di server ini.',
  'install.storage.s3': 'S3 / kompatibel S3',
  'install.storage.s3Hint': 'AWS S3, Cloudflare R2, MinIO, atau DigitalOcean Spaces.',
  'install.storage.localDir': 'Folder penyimpanan',
  'install.storage.localDirHint':
    'Relatif terhadap folder kerja server; dibuat otomatis bila belum ada.',
  'install.storage.s3Endpoint': 'Endpoint S3 (opsional)',
  'install.storage.s3EndpointPlaceholder':
    'mis. https://s3.kampus.ac.id atau https://<account>.r2.cloudflarestorage.com',
  'install.storage.s3EndpointHint':
    'Kosongkan untuk AWS S3 standar; wajib diisi untuk MinIO, Cloudflare R2, atau DigitalOcean Spaces.',
  'install.storage.s3Region': 'Region',
  'install.storage.s3RegionHint':
    'Contoh: us-east-1 (AWS/MinIO), ap-southeast-1 (AWS Singapura), atau auto (Cloudflare R2).',
  'install.storage.s3Bucket': 'Nama bucket',
  'install.storage.s3BucketPlaceholder': 'mis. elgo-uploads',
  'install.storage.s3AccessKeyId': 'Access Key ID',
  'install.storage.s3SecretAccessKey': 'Secret Access Key',
  'install.storage.s3CredentialsHint':
    'Kredensial hanya disimpan di memori halaman ini dan tidak pernah ditampilkan di ringkasan.',
  'install.storage.s3Prefix': 'Prefix folder (opsional)',
  'install.storage.s3PrefixHint':
    'Subfolder di dalam bucket, misalnya campus/uploads. Tanpa awalan titik atau “..”.',
  'install.storage.s3ForcePathStyle': 'Gunakan URL path-style (Force Path Style)',
  'install.storage.s3ForcePathStyleHint':
    'Aktifkan untuk MinIO dan sebagian layanan kompatibel S3 lokal.',
  'install.connections.test': 'Uji Koneksi',
  'install.connections.testing': 'Menguji koneksi…',
  'install.connections.resultsTitle': 'Hasil uji koneksi',
  'install.connections.needTest': 'Uji koneksi dengan nilai saat ini sebelum melanjutkan.',
  'install.connections.allOk': 'Semua koneksi berhasil. Anda dapat melanjutkan.',
  'install.connections.someFailed': 'Perbaiki komponen yang gagal, lalu uji ulang.',
  'install.connections.serverVersion': 'Versi server: {version}',
  'install.connections.alreadyInstalledTitle': 'Basis data ini sudah terpasang',
  'install.connections.alreadyInstalledBody':
    'Basis data ini sudah memiliki Administrator Sistem elgo-lms. Installer tidak akan pernah menimpanya: pilih basis data kosong, atau jalankan server dengan elgo.yaml dari instalasi tersebut.',
  'install.status.ok': 'Berhasil',
  'install.status.warning': 'Peringatan',
  'install.status.error': 'Gagal',
  'install.check.ok.database': 'Terhubung ke PostgreSQL.',
  'install.check.ok.redis': 'Terhubung ke Redis.',
  'install.check.ok.storage': 'Folder dapat ditulisi oleh server.',
  'install.check.ok.storageS3': 'Bucket S3 terhubung dan dapat ditulisi.',
  'install.check.unreachable': 'Tidak dapat dijangkau pada alamat ini.',
  'install.check.timeout': 'Tidak menjawab dalam 5 detik.',
  'install.check.authFailed': 'Kredensial ditolak oleh server.',
  'install.check.databaseMissing': 'Basis data belum ada; buat terlebih dahulu.',
  'install.check.bucketMissing': 'Bucket S3 tidak ditemukan; buat bucket terlebih dahulu.',
  'install.check.unsupportedVersion': 'Versi PostgreSQL terlalu lama; minimal versi 16.',
  'install.check.alreadyInstalled': 'Sudah berisi instalasi elgo-lms.',
  'install.check.notWritable': 'Server tidak dapat membuat atau menulisi folder ini.',
  'install.check.envMissing': 'Variabel environment server belum diatur.',
  'install.check.invalidSettings': 'Pengaturan belum valid.',
  'install.check.unsupportedDriver': 'Jenis penyimpanan ini belum didukung.',
  'install.check.failed': 'Koneksi gagal.',
  'install.check.serverSays': 'Pesan server: {message}',

  // Step 3: institution and theme
  'install.institution.title': 'Identitas institusi & tema awal',
  'install.institution.subtitle':
    'Nama, alamat, dan wajah portal Anda. Semuanya dapat disempurnakan kembali di Studio Tema.',
  'install.institution.name': 'Nama institusi atau aplikasi',
  'install.institution.namePlaceholder': 'mis. Universitas Nusantara',
  'install.institution.appUrl': 'Alamat publik portal (opsional)',
  'install.institution.appUrlHint':
    'Origin alamat ini menjadi asal browser yang diizinkan server. Biarkan bila portal diakses lewat alamat yang sedang Anda buka.',
  'install.institution.logo': 'Logo (opsional)',
  'install.institution.logoHint':
    'PNG, JPEG, atau WebP, maksimal 2 MiB. Tanpa logo, portal memakai lambang elgo-lms.',
  'install.institution.logoPreview': 'Pratinjau logo',
  'install.institution.logoRemove': 'Hapus pilihan',
  'install.institution.presetLegend': 'Preset tema',
  'install.institution.presetHint': 'Termasuk palet mode terang dan gelap.',
  'install.institution.paletteAria': 'Palet warna {name}',

  // Step 4: administrator
  'install.admin.title': 'Akun administrator utama',
  'install.admin.subtitle':
    'Akun ini memegang peran Administrator Sistem dan dapat menambahkan pengguna lain setelah instalasi.',
  'install.admin.fullName': 'Nama lengkap',
  'install.admin.email': 'Email',
  'install.admin.password': 'Kata sandi',
  'install.admin.passwordHint': 'Minimal 10 karakter, dengan huruf serta angka atau simbol.',
  'install.admin.confirmPassword': 'Konfirmasi kata sandi',
  'install.admin.usernameNote':
    'Username akun ini otomatis {username}. Anda dapat masuk dengan email maupun username tersebut.',

  // Step 5: review and install
  'install.review.title': 'Ringkasan & pemasangan',
  'install.review.subtitle': 'Periksa kembali sebelum memasang. Kata sandi tidak pernah ditampilkan.',
  'install.review.language': 'Bahasa',
  'install.review.database': 'PostgreSQL',
  'install.review.redis': 'Redis',
  'install.review.storage': 'Penyimpanan',
  'install.review.fromEnv': 'Dari environment server',
  'install.review.passwordSet': 'dengan kata sandi',
  'install.review.noPassword': 'tanpa kata sandi',
  'install.review.redisDb': 'DB {db}',
  'install.review.localDisk': 'Disk lokal · {dir}',
  'install.review.s3Endpoint': 'Endpoint S3',
  'install.review.s3EndpointAws': 'AWS S3 (bawaan)',
  'install.review.s3Region': 'Region S3',
  'install.review.s3Bucket': 'Bucket S3',
  'install.review.s3Prefix': 'Prefix S3',
  'install.review.institutionName': 'Nama',
  'install.review.appUrl': 'Alamat publik',
  'install.review.notSet': 'Tidak diatur',
  'install.review.preset': 'Preset tema',
  'install.review.logo': 'Logo',
  'install.review.noLogo': 'Tanpa logo',
  'install.review.adminName': 'Nama',
  'install.review.adminEmail': 'Email',
  'install.review.username': 'Username',
  'install.review.edit': 'Ubah',
  'install.review.editAria': 'Ubah {section}',
  'install.review.secretsNote':
    'Kunci JWT dan kunci penandatangan berkas dibuat otomatis, lalu disimpan bersama pengaturan ini di elgo.yaml (mode 0600) di server.',
  'install.review.install': 'Pasang elgo-lms',
  'install.review.installing': 'Memasang…',
  'install.review.installingNote':
    'Membuat tabel, akun, dan konfigurasi. Proses ini bisa memakan waktu hingga satu menit; jangan tutup halaman ini.',

  // Done
  'install.done.title': 'elgo-lms berhasil dipasang',
  'install.done.body':
    'Server telah beralih ke mode aplikasi tanpa perlu dimulai ulang. Masuk dengan akun administrator yang baru Anda buat.',
  'install.done.account': 'Akun administrator',
  'install.done.backupNote':
    'Simpan cadangan elgo.yaml dari server di tempat aman: berkas itu memuat kunci rahasia instalasi ini.',
  'install.done.signIn': 'Masuk ke Aplikasi',

  // Errors
  'install.error.invalidToken': 'Token setup tidak cocok. Periksa kembali log terminal server.',
  'install.error.tokenRejected':
    'Server tidak lagi menerima token ini, mungkin karena dimulai ulang. Masukkan token terbaru dari log terminal.',
  'install.error.rateLimited':
    'Terlalu banyak percobaan gagal dari perangkat ini. Tunggu beberapa menit, lalu coba lagi.',
  'install.error.network':
    'Server tidak dapat dihubungi. Pastikan backend masih berjalan, lalu coba lagi.',
  'install.error.validation': 'Server menolak beberapa isian. Periksa kolom yang ditandai.',
  'install.error.alreadyInstalled':
    'Basis data ini sudah berisi instalasi elgo-lms. Pilih basis data kosong.',
  'install.error.inProgress': 'Pemasangan lain sedang berjalan. Tunggu hingga selesai.',
  'install.error.connectionFailed':
    'Koneksi gagal saat pemasangan dimulai. Uji ulang pengaturan basis data & layanan.',
  'install.error.unexpected': 'Terjadi kesalahan tak terduga. Coba lagi.',

  // Client-side validation
  'install.validation.required': 'Wajib diisi.',
  'install.validation.host': 'Gunakan nama host atau alamat IP.',
  'install.validation.port': 'Gunakan port antara 1 dan 65535.',
  'install.validation.identifier': 'Maksimal 63 karakter.',
  'install.validation.redisAddr': 'Gunakan format host:port, misalnya 127.0.0.1:6379.',
  'install.validation.redisDb': 'Gunakan angka 0 sampai 255.',
  'install.validation.tooLong': 'Maksimal {max} karakter.',
  'install.validation.url': 'Gunakan alamat http:// atau https:// yang lengkap.',
  'install.validation.email': 'Masukkan alamat email yang valid.',
  'install.validation.password': 'Minimal 10 karakter, dengan huruf serta angka atau simbol.',
  'install.validation.passwordMismatch': 'Konfirmasi kata sandi tidak sama.',
  'install.validation.logoType': 'Gunakan berkas PNG, JPEG, atau WebP.',
  'install.validation.logoSize': 'Ukuran logo maksimal 2 MiB.',
  'install.validation.bucket':
    'Gunakan 1–63 huruf, angka, titik, garis bawah, atau tanda hubung (tanpa “..”).',
  'install.validation.region': 'Gunakan 1–64 huruf, angka, atau tanda hubung.',
  'install.validation.prefix':
    'Gunakan segmen huruf/angka dipisahkan “/” tanpa “..” atau awalan titik.',
} as const
