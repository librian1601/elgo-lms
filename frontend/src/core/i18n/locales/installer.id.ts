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
  'install.check.s3RequiredForCluster':
    'Profil Load Balancer dan Kubernetes mewajibkan penyimpanan objek kompatibel S3.',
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

  // Deployment Profiles & Cluster Settings
  'install.profile.title': 'Profil deployment',
  'install.profile.description':
    'Pilih arsitektur operasional yang akan menjalankan elgo-lms. Profil klaster memastikan penyimpanan dan jaringan siap lintas node.',
  'install.profile.standalone.title': 'Standalone (Server Tunggal)',
  'install.profile.standalone.desc':
    'Satu VPS atau server Linux dengan binary tunggal. Mendukung penyimpanan disk lokal maupun S3.',
  'install.profile.loadBalancer.title': 'Load Balancer (Multi-Node)',
  'install.profile.loadBalancer.desc':
    'Dua atau lebih server Linux di belakang Nginx atau HAProxy. Wajib S3, Trusted Proxies, dan menghasilkan elgo.yaml bersama.',
  'install.profile.kubernetes.title': 'Kubernetes (Multi-Pod)',
  'install.profile.kubernetes.desc':
    'Klaster Kubernetes dengan banyak pod. Wajib S3, Trusted Proxies, menonaktifkan auto-migrate, dan menghasilkan ConfigMap + Secret YAML.',
  'install.storage.clusterS3Required':
    'Profil {profile} mewajibkan penyimpanan objek S3-compatible agar berkas unggahan dapat diakses seragam oleh seluruh node/pod.',
  'install.cluster.title': 'Jaringan klaster & graceful draining',
  'install.cluster.description':
    'Wajib diisi untuk profil multi-node agar rate limiter membaca IP asli klien dan rolling update tidak memutus sesi aktif.',
  'install.cluster.optionalTitle': 'Pengaturan reverse proxy & drain (opsional)',
  'install.cluster.trustedProxiesLabel': 'Trusted Proxies (IP atau CIDR)',
  'install.cluster.trustedProxiesPlaceholder': '10.0.0.0/8, 172.16.0.0/12',
  'install.cluster.trustedProxiesHint':
    'Pisahkan dengan koma atau baris baru (mis. 127.0.0.1/32, ::1/128 untuk proxy lokal, atau CIDR jaringan internal Nginx/HAProxy/Ingress).',
  'install.cluster.drainDelayLabel': 'Jeda graceful drain (detik)',
  'install.cluster.drainDelayHint':
    'Waktu tunggu setelah /readyz mengembalikan 503 saat shutdown agar load balancer berhenti mengirim trafik baru (0–60 detik).',
  'install.cluster.k8sNamespaceLabel': 'Namespace Kubernetes',
  'install.cluster.k8sNamespacePlaceholder': 'elgo-lms',
  'install.cluster.k8sNamespaceHint':
    'Label DNS-1123 (huruf kecil, angka, tanda hubung; bawaan: elgo-lms) untuk ConfigMap & Secret yang dihasilkan.',

  // Profile Recommendation Assistant, Beginner Guides & Quick Presets
  'install.assistant.title': 'Asisten rekomendasi profil',
  'install.assistant.subtitle':
    'Bantu tentukan arsitektur yang pas berdasarkan spesifikasi server ini dan perkiraan beban ujian.',
  'install.assistant.hostChecking': 'Memeriksa spesifikasi server ini…',
  'install.assistant.hostUnavailable':
    'Spesifikasi server tidak dapat dibaca; rekomendasi memakai estimasi bawaan.',
  'install.assistant.hostRetry': 'Cek ulang',
  'install.assistant.hostPrefix': 'Server ini:',
  'install.assistant.hostCpu': '{cores} vCPU',
  'install.assistant.hostRam': '{ram} RAM',
  'install.assistant.hostDisk': '{disk} disk tersedia',
  'install.assistant.runtime.kubernetes': 'Kubernetes',
  'install.assistant.runtime.container': 'Container',
  'install.assistant.runtime.bare_metal': 'VPS / Bare Metal',
  'install.assistant.hostingLabel': 'Lokasi server',
  'install.assistant.hosting.local_lan': 'Server lokal / jaringan sekolah (LAN)',
  'install.assistant.hosting.cloud_hosting': 'Hosting / VPS / Cloud publik',
  'install.assistant.tierLabel': 'Jenis perangkat',
  'install.assistant.tier.standard_pc': 'PC biasa / server lab sederhana',
  'install.assistant.tier.vps_dedicated': 'VPS / Dedicated Server',
  'install.assistant.tier.k8s_cluster': 'Sudah memiliki klaster Kubernetes',
  'install.assistant.usersLabel': 'Perkiraan peserta ujian bersamaan',
  'install.assistant.usersHint':
    'Jumlah siswa yang mengerjakan kuis atau ujian pada waktu bersamaan saat puncak.',
  'install.assistant.preset200': '≤ 200',
  'install.assistant.preset500': '500',
  'install.assistant.preset1500': '1.500',
  'install.assistant.preset4000': '4.000+',
  'install.assistant.haLabel': 'Tetap online jika 1 server mati (High Availability)',
  'install.assistant.haHint':
    'Centang bila ujian tidak boleh terhenti saat satu server mengalami gangguan atau pemeliharaan.',
  'install.assistant.recommendedLabel': 'Rekomendasi:',
  'install.assistant.recommendedTag': 'Direkomendasikan',
  'install.assistant.apply': 'Terapkan rekomendasi & setelan awal',
  'install.assistant.applied': 'Sudah diterapkan',
  'install.assistant.appliedFeedback':
    'Profil dan setelan awal (SSL, penyimpanan & proxy) sudah diterapkan. Anda tetap bebas mengubah kolom mana pun di bawah.',
  'install.assistant.comparisonTitle': 'Perbandingan singkat 3 profil',
  'install.assistant.capacityLine':
    'Estimasi kapasitas server ini: ~{capacity} peserta ujian bersamaan.',
  'install.assistant.nodesLine': 'Perkiraan kebutuhan: minimal {nodes} server/pod aktif.',
  'install.assistant.reason.kubernetes_runtime':
    'Aplikasi ini terdeteksi berjalan di dalam klaster Kubernetes, sehingga profil Kubernetes paling selaras untuk menghasilkan ConfigMap & Secret siap pakai.',
  'install.assistant.reason.k8s_cluster_selected':
    'Karena Anda sudah memiliki klaster Kubernetes, profil Kubernetes paling selaras untuk menghasilkan ConfigMap & Secret siap pakai.',
  'install.assistant.reason.large_scale_kubernetes':
    'Beban di atas 3.000 peserta bersamaan cocok dijalankan di Kubernetes agar jumlah pod dapat diskalakan otomatis saat ujian besar berlangsung.',
  'install.assistant.reason.standard_pc_ha_load_balancer':
    'Untuk PC biasa atau server lab dengan kebutuhan High Availability, profil Load Balancer memakai 2+ PC jauh lebih praktis dan stabil dibanding Kubernetes.',
  'install.assistant.reason.standard_pc_scale_load_balancer':
    'Target {users} peserta melebihi kapasitas nyaman 1 PC ini (~{capacity} peserta). Gunakan Load Balancer dengan beberapa PC—jauh lebih cocok untuk perangkat lab dibanding Kubernetes.',
  'install.assistant.reason.ha_required':
    'Karena Anda mengaktifkan High Availability, profil Load Balancer menjalankan minimal 2 server agar layanan tetap hidup meski 1 server berhenti.',
  'install.assistant.reason.exceeds_single_node':
    'Target {users} peserta melebihi kapasitas nyaman server tunggal ini (~{capacity} peserta), sehingga beban sebaiknya dibagi ke beberapa server dengan Load Balancer.',
  'install.assistant.reason.standalone_sufficient':
    'Server ini cukup nyaman untuk {users} peserta bersamaan. Profil Standalone paling sederhana, hemat biaya, dan tidak mewajibkan S3 maupun load balancer.',
  'install.assistant.tip.low_disk_local_storage':
    'Ruang disk kosong di server ini kurang dari 2 GB. Jika memakai disk lokal untuk berkas kursus dan tugas, segera tambah kapasitas disk atau gunakan penyimpanan S3.',
  'install.assistant.tip.undersized_host_for_target':
    'Spesifikasi server ini terlalu kecil untuk menampung {users} peserta sendirian. Siapkan server tambahan di belakang load balancer atau tingkatkan vCPU & RAM.',
  'install.assistant.tip.tight_headroom_host':
    'Target peserta mendekati batas nyaman server ini (~{capacity} peserta). Pertimbangkan sedikit cadangan RAM/CPU sebelum jadwal ujian serentak.',
  'install.assistant.tip.standard_pc_no_kubernetes':
    'PC biasa lebih cocok memakai 2+ PC di belakang Load Balancer dengan 1 server pusat untuk PostgreSQL, Redis, dan MinIO; Kubernetes memerlukan dedicated server atau klaster terkelola.',
  'install.assistant.tip.lb_alternative_for_large_scale':
    'Belum memiliki klaster Kubernetes? Profil Load Balancer dengan beberapa VPS berukuran besar juga tetap dapat digunakan.',
  'install.assistant.tip.prepare_s3_and_proxy':
    'Siapkan bucket penyimpanan S3 (mis. MinIO, Cloudflare R2, atau AWS S3) serta alamat CIDR proxy/load balancer Anda di bawah ini.',
  'install.assistant.tip.standalone_simple_ops':
    'Anda tetap dapat beralih ke Load Balancer atau Kubernetes kapan saja di kemudian hari bila jumlah siswa berkembang.',
  'install.assistant.guidance.local_lan_standalone':
    'Setelan LAN lokal: mode SSL “prefer” cocok untuk jaringan sekolah dan berkas dapat disimpan langsung di disk lokal.',
  'install.assistant.guidance.local_lan_load_balancer':
    'Setelan LAN lokal: gunakan 1 PC/server utama untuk PostgreSQL (SSL “prefer”), Redis, dan MinIO (Force Path Style aktif), lalu salin elgo.yaml ke PC lainnya.',
  'install.assistant.guidance.local_lan_kubernetes':
    'Setelan LAN Kubernetes: gunakan SSL “prefer” pada jaringan internal, MinIO (Force Path Style aktif), dan CIDR jaringan LAN (192.168.0.0/16).',
  'install.assistant.guidance.cloud_hosting_standalone':
    'Setelan Cloud/VPS: gunakan SSL “require” untuk koneksi PostgreSQL; baik disk lokal maupun S3/R2 sama-sama didukung.',
  'install.assistant.guidance.cloud_hosting_load_balancer':
    'Setelan Cloud/VPS: gunakan managed PostgreSQL (SSL “require”), Redis bersama, serta AWS S3 / Cloudflare R2 / Spaces (Force Path Style nonaktif).',
  'install.assistant.guidance.cloud_hosting_kubernetes':
    'Setelan Cloud Kubernetes: gunakan managed PostgreSQL (SSL “require”), Redis bersama, AWS S3 / Cloudflare R2 / Spaces, dan CIDR jaringan privat klaster (10.0.0.0/8, 172.16.0.0/12).',

  'install.guide.profileTrigger': 'Butuh bantuan memilih profil & mengisi pengaturan?',
  'install.guide.profileColName': 'Profil',
  'install.guide.profileColBestFor': 'Cocok untuk siapa',
  'install.guide.profileColPrepare': 'Yang perlu disiapkan',
  'install.guide.profileStandaloneBestFor':
    'Sekolah, pelatihan, atau kampus kecil–menengah yang baru memulai di 1 VPS.',
  'install.guide.profileStandalonePrepare':
    '1 server Linux + PostgreSQL + Redis. Berkas boleh di disk lokal (paling praktis).',
  'install.guide.profileLoadBalancerBestFor':
    'Ujian serentak berskala menengah–besar atau butuh layanan tetap hidup bila 1 server mati.',
  'install.guide.profileLoadBalancerPrepare':
    '2+ server Linux, Nginx/HAProxy di depan, PostgreSQL & Redis bersama, plus penyimpanan S3.',
  'install.guide.profileKubernetesBestFor':
    'Institusi besar / multi-kampus yang sudah mengoperasikan klaster Kubernetes.',
  'install.guide.profileKubernetesPrepare':
    'Klaster Kubernetes + Ingress, PostgreSQL & Redis eksternal, serta bucket S3.',

  'install.guide.s3Trigger': 'Butuh panduan mengisi bagian ini?',
  'install.guide.s3Intro':
    'Penyimpanan S3 menyimpan berkas unggahan (materi, tugas, logo) di tempat terpusat agar semua server membaca berkas yang sama.',
  'install.guide.s3Aws':
    'AWS S3: kosongkan kolom Endpoint, isi Region (mis. ap-southeast-1), nama Bucket, dan Access/Secret Key. Force Path Style tidak perlu dicentang.',
  'install.guide.s3R2':
    'Cloudflare R2: isi Endpoint https://<account-id>.r2.cloudflarestorage.com, isi Region dengan “auto”, lalu masukkan Bucket dan API Token S3.',
  'install.guide.s3Minio':
    'MinIO (self-hosted): isi Endpoint server MinIO Anda, Region “us-east-1”, nama Bucket, kunci akses, dan centang “Force Path Style”.',

  'install.guide.clusterTrigger': 'Butuh panduan mengisi bagian ini?',
  'install.guide.clusterTrustedProxies':
    'Trusted Proxies adalah alamat IP/jaringan dari reverse proxy atau load balancer (Caddy, Nginx, HAProxy, Ingress) yang berada di depan elgo-lms. Tanpa ini, server hanya melihat IP proxy dan pembatas login bisa salah memblokir semua pengguna.',
  'install.guide.clusterDrainDelay':
    'Jeda graceful drain (bawaan 5 detik pada klaster) memberi waktu bagi load balancer untuk menghentikan trafik baru setelah /readyz berstatus 503 saat pembaruan server, sehingga peserta ujian tidak terputus mendadak.',

  'install.cluster.quickPresetsLabel': 'Isi cepat:',
  'install.cluster.presetLocalProxy': '+ Proxy di server ini (127.0.0.1/32)',
  'install.cluster.presetPrivateNetwork':
    '+ Jaringan privat / Docker (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16)',

  'install.review.deploymentProfile': 'Profil deployment',
  'install.review.trustedProxies': 'Trusted proxies',
  'install.review.drainDelay': 'Jeda graceful drain',
  'install.review.drainDelayValue': '{seconds} detik',
  'install.review.k8sNamespace': 'Namespace Kubernetes',
  'install.review.secretsNoteLoadBalancer':
    'Kunci JWT dan kunci penandatangan berkas 256-bit dibuat otomatis dan disimpan di elgo.yaml (mode 0600). Pada langkah selesai Anda akan menerima salinan sekali-lihat untuk diterapkan ke node lain.',
  'install.review.secretsNoteKubernetes':
    'Kunci JWT dan kunci penandatangan berkas 256-bit dibuat otomatis, dengan AUTO_MIGRATE=false. Pada langkah selesai Anda akan menerima berkas configmap.yaml dan secret.yaml sekali-lihat siap diterapkan ke klaster.',

  'install.done.artifactsTitle': 'Artefak konfigurasi sekali-lihat',
  'install.done.artifactsWarning':
    'Rahasia di bawah ini hanya ditampilkan SATU KALI di memori tab browser ini dan tidak dicatat di log server atau penyimpanan browser. Unduh atau salin semua berkas sebelum melanjutkan.',
  'install.done.k8sReadOnlyNote':
    'Instance ini berjalan tanpa menulis elgo.yaml ke disk lokal. Terapkan ConfigMap dan Secret di bawah ini ke klaster Kubernetes Anda agar replika berikutnya boot langsung ke Live Mode.',
  'install.done.containsSecrets': 'Memuat rahasia',
  'install.done.nonSensitive': 'Non-rahasia',
  'install.done.copy': 'Salin',
  'install.done.copied': 'Tersalin',
  'install.done.download': 'Unduh berkas',
  'install.done.downloaded': 'Terunduh',
  'install.done.showPreview': 'Lihat pratinjau',
  'install.done.hidePreview': 'Sembunyikan pratinjau',
  'install.done.nextStepsTitle': 'Langkah lanjutan klaster',
  'install.done.nextStepsLoadBalancer':
    'Salin berkas elgo.yaml ini (mode 0600) ke node 2, 3, dst. agar seluruh node berbagi JWT_SECRET & STORAGE_SIGNING_SECRET yang sama, lalu arahkan load balancer menggunakan contoh di deploy/loadbalancer/ (Nginx atau HAProxy).',
  'install.done.nextStepsKubernetes':
    'Simpan secret.yaml di brankas rahasia Anda (jangan commit ke Git), lalu terapkan ke klaster bersama manifest di deploy/k8s/: kubectl apply -f configmap.yaml && kubectl apply -f secret.yaml, lanjutkan dengan deploy/k8s/deployment.yaml.',
  'install.done.leaveDialogTitle': 'Artefak konfigurasi belum disimpan',
  'install.done.leaveDialogDesc':
    'Anda belum mengunduh atau menyalin seluruh berkas konfigurasi sekali-lihat. Jika Anda meninggalkan halaman ini, kunci JWT dan rahasia yang baru dibuat tidak dapat ditampilkan kembali.',
  'install.done.leaveDialogStay': 'Tetap di sini & unduh',
  'install.done.leaveDialogProceed': 'Tetap masuk ke aplikasi',

  'install.validation.trustedProxiesRequired':
    'Masukkan minimal satu alamat IP atau CIDR proxy untuk profil multi-node.',
  'install.validation.trustedProxiesInvalid':
    'Alamat IP/CIDR tidak valid: “{value}”. Contoh valid: 10.0.0.0/8 atau 127.0.0.1/32.',
  'install.validation.trustedProxiesTooMany': 'Maksimal 64 entri IP/CIDR.',
  'install.validation.drainDelay': 'Masukkan angka bulat antara 0 hingga 60 detik.',
  'install.validation.k8sNamespace':
    'Gunakan 1–63 huruf kecil, angka, atau tanda hubung (diawali & diakhiri huruf/angka).',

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
