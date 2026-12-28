/** Self-registration and Google sign-in: the public pages, their settings, and approvals. */
export const registrationIdMessages = {
  // Sign-in page
  'auth.emailNotVerified':
    'Alamat email Anda belum diverifikasi. Buka tautan di email verifikasi, atau minta tautan baru.',
  'auth.pendingApproval':
    'Akun Anda sedang ditinjau administrator. Anda akan diberi tahu lewat email setelah disetujui.',
  'auth.accountRejected':
    'Pendaftaran akun Anda tidak disetujui. Hubungi administrator portal jika menurut Anda ini keliru.',
  'auth.noAccount': 'Belum punya akun?',
  'auth.registerLink': 'Daftar sekarang',
  'auth.haveAccount': 'Sudah punya akun?',
  'auth.goToSignIn': 'Masuk',
  'auth.backToSignIn': 'Kembali ke halaman masuk',
  'auth.forgotPasswordLink': 'Lupa kata sandi?',
  'auth.or': 'atau',
  'auth.continueWithGoogle': 'Lanjutkan dengan Google',
  'auth.continueWithProvider': 'Lanjutkan dengan {name}',
  'auth.signInMethodAria': 'Pilih metode masuk',
  'auth.localAccountTab': 'Akun Lokal',
  'auth.ldapUsernameLabel': 'Nama pengguna atau email direktori',
  'auth.ldapUsernamePlaceholder': 'Masukkan nama pengguna direktori…',
  'auth.ldap.invalidCredentials': 'Nama pengguna atau kata sandi direktori tidak cocok.',
  'auth.ldap.disabled': 'Masuk melalui LDAP / Active Directory sedang tidak aktif.',
  'auth.ldap.unavailable':
    'Server direktori LDAP sedang tidak dapat dihubungi. Coba lagi beberapa saat lagi.',
  'auth.ldap.registrationClosed':
    'Akun direktori Anda belum terdaftar di portal ini dan pendaftaran mandiri ditutup. Hubungi administrator.',

  // Forgot & reset password
  'auth.forgot.title': 'Lupa kata sandi',
  'auth.forgot.subtitle':
    'Masukkan alamat email akun Anda untuk menerima tautan atur ulang kata sandi.',
  'auth.forgot.loading': 'Memuat halaman atur ulang kata sandi…',
  'auth.forgot.loadError': 'Pengaturan autentikasi tidak dapat dimuat.',
  'auth.forgot.unavailableTitle': 'Atur ulang kata sandi belum tersedia',
  'auth.forgot.unavailableBody':
    'Layanan email portal belum dikonfigurasi, sehingga tautan atur ulang kata sandi tidak dapat dikirim. Hubungi administrator situs untuk bantuan.',
  'auth.forgot.submit': 'Kirim tautan atur ulang',
  'auth.forgot.submitting': 'Mengirim…',
  'auth.forgot.sentTitle': 'Periksa kotak masuk email Anda',
  'auth.forgot.sentBody':
    'Jika alamat {email} terdaftar dan aktif, tautan atur ulang kata sandi telah dikirim. Tautan berlaku selama 1 jam.',
  'auth.forgot.sentHint':
    'Tidak menemukan emailnya? Periksa folder spam atau hubungi administrator portal.',
  'auth.forgot.rateLimited': 'Terlalu banyak percobaan. Tunggu beberapa menit, lalu coba lagi.',
  'auth.reset.title': 'Atur ulang kata sandi',
  'auth.reset.loading': 'Memuat halaman atur ulang kata sandi…',
  'auth.reset.subtitle':
    'Buat kata sandi baru untuk akun Anda. Seluruh sesi aktif di perangkat lain akan dikeluarkan.',
  'auth.reset.submit': 'Simpan kata sandi baru',
  'auth.reset.submitting': 'Menyimpan…',
  'auth.reset.successTitle': 'Kata sandi diperbarui',
  'auth.reset.successBody':
    'Kata sandi Anda berhasil diubah dan seluruh sesi sebelumnya telah diakhiri. Silakan masuk dengan kata sandi baru.',
  'auth.reset.invalidTitle': 'Tautan atur ulang tidak berlaku',
  'auth.reset.invalidBody':
    'Tautan ini sudah kedaluwarsa, sudah pernah digunakan, atau tidak lengkap. Minta tautan baru untuk melanjutkan.',
  'auth.reset.requestNewLink': 'Minta tautan baru',

  // Back from Google
  'oauth.title': 'Masuk dengan Google',
  'oauth.completing': 'Menyelesaikan proses masuk…',
  'oauth.cancelled': 'Masuk dengan Google dibatalkan.',
  'oauth.sessionFailed':
    'Google sudah mengonfirmasi akun Anda, tetapi sesi portal belum dapat dibuka. Coba lagi sebentar lagi.',
  'oauth.pendingTitle': 'Menunggu persetujuan',
  'oauth.pendingBody':
    'Akun Google Anda berhasil didaftarkan dan sedang menunggu persetujuan administrator. Setelah disetujui, masuk lagi dengan Google.',
  'oauth.errorTitle': 'Belum dapat masuk',
  'oauth.error.disabled':
    'Masuk dengan Google sedang tidak tersedia di portal ini. Gunakan email atau nama pengguna Anda.',
  'oauth.error.unavailable':
    'Layanan masuk dengan Google sedang tidak dapat dihubungi. Coba lagi beberapa saat lagi.',
  'oauth.error.failed':
    'Proses masuk dengan Google tidak berhasil. Coba lagi, atau hubungi administrator portal jika masalah berlanjut.',
  'oauth.error.invalidState':
    'Proses masuk ini sudah kedaluwarsa, sudah dipakai, atau dimulai di browser lain. Ulangi dari halaman masuk.',
  'oauth.error.emailUnverified':
    'Alamat email akun Google Anda belum diverifikasi. Verifikasi dulu di Google, lalu coba lagi.',
  'oauth.error.registrationClosed':
    'Belum ada akun portal dengan alamat email Google ini, dan pendaftaran mandiri tidak dibuka. Hubungi administrator portal jika Anda memerlukan akun.',
  'oauth.error.domain':
    'Pendaftaran hanya untuk alamat email dari domain tertentu. Pilih akun Google dengan domain yang diizinkan.',
  'oauth.error.identityConflict':
    'Akun portal dengan alamat email ini sudah tertaut ke akun penyedia lain. Hubungi administrator portal.',
  'oauth.error.oidcDisabled': 'Masuk melalui Generic OIDC sedang tidak aktif di portal ini.',
  'oauth.error.oidcUnavailable':
    'Penyedia identitas OIDC sedang tidak dapat dihubungi. Coba lagi beberapa saat lagi.',
  'oauth.error.oidcFailed':
    'Autentikasi OIDC tidak berhasil. Coba lagi atau hubungi administrator portal.',
  'oauth.error.casDisabled': 'Masuk melalui CAS SSO sedang tidak aktif di portal ini.',
  'oauth.error.casUnavailable':
    'Server CAS sedang tidak dapat dihubungi. Coba lagi beberapa saat lagi.',
  'oauth.error.casFailed':
    'Autentikasi CAS tidak berhasil. Coba lagi atau hubungi administrator portal.',
  'oauth.error.invalidTicket':
    'Tiket masuk CAS tidak valid atau sudah kedaluwarsa. Ulangi proses masuk dari halaman masuk.',
  'oauth.error.providerError':
    'Penyedia identitas mengembalikan kesalahan saat autentikasi. Coba lagi atau hubungi administrator.',

  // Asking for another verification email
  'resend.action': 'Kirim ulang email verifikasi',
  'resend.sending': 'Mengirim…',
  'resend.emailHint': 'Alamat yang Anda pakai saat mendaftar.',
  'resend.sent':
    'Jika {email} terdaftar dan belum diverifikasi, tautan baru sudah dikirim. Periksa juga folder spam.',
  'resend.rateLimited': 'Terlalu banyak permintaan. Tunggu beberapa menit, lalu coba lagi.',

  // Registration page
  'register.title': 'Daftar akun',
  'register.subtitle': 'Isi data Anda. Kami akan mengirim tautan verifikasi ke alamat email Anda.',
  'register.googleSubtitle': 'Gunakan akun Google Anda untuk mendaftar di portal ini.',
  'register.loading': 'Memuat formulir pendaftaran…',
  'register.loadError': 'Formulir pendaftaran tidak dapat dimuat.',
  'register.closedTitle': 'Pendaftaran tidak dibuka',
  'register.closedBody':
    'Saat ini portal tidak menerima pendaftaran mandiri. Hubungi administrator portal jika Anda memerlukan akun.',
  'register.approvalNote': 'Akun baru dapat dipakai setelah disetujui administrator.',
  'register.domainNote': 'Pendaftaran hanya untuk alamat email dari domain: {domains}.',
  'register.firstNamePlaceholder': 'Masukkan nama depan…',
  'register.lastNamePlaceholder': 'Masukkan nama belakang…',
  'register.passwordPlaceholder': 'Buat kata sandi…',
  'register.confirmPassword': 'Konfirmasi kata sandi',
  'register.confirmPlaceholder': 'Ulangi kata sandi…',
  'register.submit': 'Daftar',
  'register.submitting': 'Mendaftarkan…',
  'register.noEmailYet': 'Belum menerima email verifikasi?',
  'register.error.required': 'Wajib diisi.',
  'register.error.nameLength': 'Maksimal 100 karakter.',
  'register.error.username':
    'Gunakan 3–64 huruf, angka, titik, garis bawah, atau tanda hubung.',
  'register.error.email': 'Masukkan alamat email yang valid.',
  'register.error.domain': 'Gunakan alamat email dari domain yang diizinkan.',
  'register.error.password': 'Isi 8 sampai 128 karakter.',
  'register.error.passwordMismatch': 'Konfirmasi tidak sama dengan kata sandi.',
  'register.error.emailTaken': 'Alamat email ini sudah terdaftar.',
  'register.error.usernameTaken': 'Nama pengguna ini sudah dipakai. Pilih yang lain.',
  'register.error.conflict': 'Nama pengguna atau email baru saja dipakai akun lain. Ganti lalu coba lagi.',
  'register.error.delivery':
    'Email verifikasi tidak dapat dikirim, jadi akun belum dibuat. Periksa alamat email Anda, atau coba lagi nanti.',

  // After registering
  'register.sentTitle': 'Periksa kotak masuk email Anda',
  'register.sentBody':
    'Kami mengirim tautan verifikasi ke {email}. Buka tautan itu dalam 24 jam untuk mengaktifkan akun.',
  'register.sentApprovalNote':
    'Setelah email diverifikasi, administrator akan meninjau akun Anda sebelum dapat dipakai.',
  'register.sentHelp': 'Tidak menemukan emailnya? Periksa folder spam, atau minta dikirim ulang.',

  // Verification page
  'verify.title': 'Verifikasi email',
  'verify.checking': 'Memverifikasi alamat email Anda…',
  'verify.activeTitle': 'Email terverifikasi',
  'verify.activeBody': 'Akun Anda sudah aktif. Silakan masuk untuk mulai belajar.',
  'verify.signInNow': 'Masuk sekarang',
  'verify.pendingTitle': 'Email terverifikasi, menunggu persetujuan',
  'verify.pendingBody':
    'Akun Anda sedang ditinjau administrator. Anda akan diberi tahu lewat email setelah disetujui.',
  'verify.rejectedTitle': 'Pendaftaran tidak disetujui',
  'verify.invalidTitle': 'Tautan tidak berlaku',
  'verify.invalidBody':
    'Tautan ini sudah kedaluwarsa, sudah dipakai, atau tidak lengkap. Jika email Anda sudah terverifikasi, Anda bisa langsung masuk. Jika belum, minta tautan baru.',
  'verify.requestTitle': 'Minta email verifikasi',
  'verify.requestBody': 'Masukkan alamat email Anda untuk menerima tautan verifikasi baru.',
  'verify.failedTitle': 'Verifikasi belum berhasil',
  'verify.failedBody': 'Terjadi gangguan saat memverifikasi alamat email Anda. Coba lagi sebentar lagi.',

  // Email (SMTP) settings
  'admin.smtp.loading': 'Memuat pengaturan email…',
  'admin.smtp.loadError': 'Pengaturan email tidak dapat dimuat.',
  'admin.smtp.saveError': 'Pengaturan email gagal disimpan.',
  'admin.smtp.saved': 'Pengaturan email disimpan.',
  'admin.smtp.enabled': 'Aktifkan SMTP',
  'admin.smtp.enabledHint':
    'Selama nonaktif, portal tidak mengirim email dan pendaftaran mandiri tidak dapat dibuka.',
  'admin.smtp.serverHeading': 'Server',
  'admin.smtp.host': 'Host',
  'admin.smtp.hostPlaceholder': 'Masukkan nama host atau alamat IP…',
  'admin.smtp.port': 'Port',
  'admin.smtp.encryption': 'Enkripsi',
  'admin.smtp.encryptionStarttls': 'STARTTLS',
  'admin.smtp.encryptionTls': 'TLS',
  'admin.smtp.encryptionNone': 'Tanpa enkripsi',
  'admin.smtp.encryptionStarttlsHint':
    'Koneksi ditingkatkan ke TLS sebelum masuk, biasanya di port 587.',
  'admin.smtp.encryptionTlsHint': 'Terenkripsi sejak awal koneksi, biasanya di port 465.',
  'admin.smtp.encryptionNoneHint':
    'Isi email dikirim terbuka. Pakai hanya untuk server di mesin yang sama.',
  'admin.smtp.signInHeading': 'Akun server',
  'admin.smtp.username': 'Nama pengguna',
  'admin.smtp.usernameHint': 'Kosongkan jika server tidak meminta login.',
  'admin.smtp.password': 'Kata sandi',
  'admin.smtp.passwordHint': 'Disimpan terenkripsi dan tidak pernah ditampilkan lagi.',
  'admin.smtp.passwordStored': 'Kata sandi tersimpan',
  'admin.smtp.passwordChange': 'Ganti',
  'admin.smtp.passwordRemove': 'Hapus',
  'admin.smtp.passwordRemoving': 'Kata sandi akan dihapus saat disimpan',
  'admin.smtp.passwordKeep': 'Pertahankan kata sandi tersimpan',
  'admin.smtp.senderHeading': 'Pengirim',
  'admin.smtp.fromName': 'Nama pengirim',
  'admin.smtp.fromNamePlaceholder': 'Masukkan nama pengirim…',
  'admin.smtp.fromNameHint': 'Kosongkan untuk memakai nama portal.',
  'admin.smtp.fromAddress': 'Email pengirim',
  'admin.smtp.fromAddressPlaceholder': 'Masukkan alamat email pengirim…',
  'admin.smtp.testTitle': 'Kirim email uji coba',
  'admin.smtp.testHint':
    'Memakai pengaturan yang tersimpan, termasuk saat SMTP masih nonaktif.',
  'admin.smtp.testTo': 'Kirim ke',
  'admin.smtp.testSubmit': 'Kirim email uji coba',
  'admin.smtp.testSending': 'Mengirim…',
  'admin.smtp.testSaveFirst': 'Simpan perubahan dulu sebelum menguji.',
  'admin.smtp.testNeedsServer': 'Simpan host dan email pengirim dulu sebelum menguji.',
  'admin.smtp.testSuccess':
    'Server SMTP menerima email untuk {email}. Periksa kotak masuk dan folder spam.',
  'admin.smtp.testFailedTitle': 'Email uji coba gagal dikirim',
  'admin.smtp.testServerReply': 'Jawaban server',
  'admin.smtp.testError': 'Email uji coba tidak dapat dikirim.',
  'admin.smtp.failure.hostNotFound': 'Host tidak ditemukan. Periksa penulisan nama host.',
  'admin.smtp.failure.connectionFailed':
    'Server menolak koneksi atau tidak terjangkau. Periksa host, port, dan firewall.',
  'admin.smtp.failure.timeout':
    'Server tidak menjawab dalam 15 detik. Periksa host, port, dan jenis enkripsi.',
  'admin.smtp.failure.starttlsUnsupported':
    'Server tidak menawarkan STARTTLS di port ini. Coba port lain atau pilih TLS.',
  'admin.smtp.failure.tlsFailed':
    'Koneksi TLS gagal. Periksa jenis enkripsi, port, dan sertifikat server.',
  'admin.smtp.failure.insecureAuth':
    'Login dibatalkan karena kata sandi akan terkirim tanpa enkripsi. Pilih STARTTLS atau TLS.',
  'admin.smtp.failure.authFailed': 'Server menolak nama pengguna atau kata sandi.',
  'admin.smtp.failure.senderRejected': 'Server menolak alamat email pengirim.',
  'admin.smtp.failure.recipientRejected': 'Server menolak alamat email penerima.',
  'admin.smtp.failure.messageRejected': 'Server menolak isi email.',
  'admin.smtp.failure.invalidMessage':
    'Email tidak dapat disusun. Periksa nama pengirim dan alamat email.',
  'admin.smtp.failure.passwordUnreadable':
    'Kata sandi tersimpan tidak dapat dibaca lagi, biasanya karena JWT_SECRET berubah. Isi ulang kata sandinya.',

  // Authentication & registration settings
  'admin.auth.loading': 'Memuat pengaturan pendaftaran…',
  'admin.auth.loadError': 'Pengaturan pendaftaran tidak dapat dimuat.',
  'admin.auth.saveError': 'Pengaturan pendaftaran gagal disimpan.',
  'admin.auth.saved': 'Pengaturan pendaftaran disimpan.',
  'admin.auth.modeLegend': 'Pendaftaran mandiri',
  'admin.auth.modeClosed': 'Ditutup',
  'admin.auth.modeClosedHint': 'Hanya administrator yang dapat membuat akun.',
  'admin.auth.modeOpen': 'Terbuka untuk umum',
  'admin.auth.modeOpenHint':
    'Siapa pun dapat mendaftar. Akun langsung aktif setelah email diverifikasi.',
  'admin.auth.modeApproval': 'Perlu persetujuan admin',
  'admin.auth.modeApprovalHint':
    'Siapa pun dapat mendaftar, tetapi hanya bisa masuk setelah email diverifikasi dan administrator menyetujuinya.',
  'admin.auth.smtpWarning':
    'SMTP belum aktif, jadi email verifikasi tidak dapat dikirim. Pendaftaran dengan email tetap tertutup bagi pengunjung sampai SMTP diaktifkan.',
  'admin.auth.smtpLink': 'Buka pengaturan Email (SMTP)',
  'admin.auth.domains': 'Domain email yang diizinkan (opsional)',
  'admin.auth.domainsPlaceholder': 'Satu domain per baris…',
  'admin.auth.domainsHint':
    'Biarkan kosong untuk mengizinkan semua domain. Subdomain harus ditulis tersendiri.',
  'admin.auth.queueLink': 'Lihat pendaftar yang menunggu persetujuan',
  'admin.auth.googleHeading': 'Masuk dengan Google (OAuth 2)',
  'admin.auth.googleModes':
    'Mengikuti pendaftaran mandiri di atas. “Ditutup” hanya menerima akun yang sudah terdaftar, “Terbuka untuk umum” otomatis membuat akun, dan “Perlu persetujuan admin” memasukkan akun baru ke antrean persetujuan.',
  'admin.auth.googleEnabled': 'Aktifkan OAuth 2 Google',
  'admin.auth.googleEnabledHint':
    'Menampilkan tombol “Lanjutkan dengan Google” di halaman masuk dan pendaftaran.',
  'admin.auth.googleRedirectUri': 'Authorized Redirect URI',
  'admin.auth.googleRedirectHint':
    'Tempelkan alamat ini di Google Cloud Console, pada OAuth client berjenis Web application.',
  'admin.auth.redirectOriginMismatch':
    'Browser Anda mengakses API lewat {address}, berbeda dari alamat di atas. Masuk dengan {provider} akan gagal sampai API_ORIGIN di konfigurasi server disamakan.',
  'admin.auth.googleCopy': 'Salin',
  'admin.auth.googleCopied': 'Tersalin',
  'admin.auth.googleCopyFailed':
    'Gagal menyalin otomatis. Alamat sudah dipilih, salin secara manual.',
  'admin.auth.googleClientId': 'Google Client ID',
  'admin.auth.googleClientIdPlaceholder': 'Masukkan Client ID…',
  'admin.auth.googleClientSecret': 'Google Client Secret',
  'admin.auth.googleSecretHint': 'Disimpan terenkripsi dan tidak pernah ditampilkan lagi.',
  'admin.auth.googleSecretStored': 'Rahasia tersimpan',
  'admin.auth.googleSecretRemoving': 'Rahasia akan dihapus saat disimpan',
  'admin.auth.googleSecretKeep': 'Pertahankan rahasia tersimpan',
  'admin.auth.googleSecretUnreadable':
    'Client Secret tersimpan tidak dapat dibaca lagi, biasanya karena JWT_SECRET berubah. Masuk dengan Google tidak aktif sampai Anda mengisinya ulang.',
  'admin.auth.googleIdMissing': 'Isi Client ID untuk mengaktifkan Google.',
  'admin.auth.googleSecretMissing': 'Isi Client Secret untuk mengaktifkan Google.',
  'admin.auth.validationError': 'Periksa kolom yang ditandai sebelum menyimpan.',
  'admin.auth.tabsAria': 'Pilih penyedia autentikasi',
  'admin.auth.tabRegistration': 'Pendaftaran Mandiri',
  'admin.auth.tabGoogle': 'Google OAuth 2',
  'admin.auth.tabOidc': 'Generic OIDC',
  'admin.auth.tabLdap': 'LDAP / AD',
  'admin.auth.tabCas': 'CAS',
  'admin.auth.displayName': 'Nama tampilan tombol',
  'admin.auth.errInvalidUrl': 'Gunakan URL http:// atau https:// yang valid tanpa spasi atau query.',
  'admin.auth.attrMappingHeading': 'Pemetaan atribut pengguna',
  'admin.auth.attrEmail': 'Atribut email',
  'admin.auth.attrFirstName': 'Atribut nama depan',
  'admin.auth.attrLastName': 'Atribut nama belakang',

  // Generic OIDC settings
  'admin.auth.oidcHeading': 'Generic OpenID Connect (OIDC)',
  'admin.auth.oidcDesc':
    'Hubungkan Microsoft Entra ID, Keycloak, Google Workspace, Okta, atau penyedia OIDC 1.0 lainnya dengan PKCE (S256) dan verifikasi JWKS.',
  'admin.auth.oidcEnabled': 'Aktifkan Generic OIDC',
  'admin.auth.oidcEnabledHint': 'Menampilkan tombol SSO OIDC di halaman masuk dan pendaftaran.',
  'admin.auth.oidcSecretUnreadable':
    'Client Secret OIDC tersimpan tidak dapat didekripsi (mis. karena JWT_SECRET berubah). Isi ulang atau hapus rahasia tersebut.',
  'admin.auth.oidcRedirectUri': 'OIDC Redirect URI',
  'admin.auth.oidcRedirectHint':
    'Daftarkan alamat ini sebagai Redirect URI pada aplikasi OIDC di penyedia identitas Anda.',
  'admin.auth.oidcScopes': 'Scopes',
  'admin.auth.oidcScopesHint': 'Pisahkan dengan spasi; wajib menyertakan openid.',
  'admin.auth.oidcIssuerUrl': 'Issuer URL',
  'admin.auth.oidcIssuerHint':
    'URL dasar penyedia yang melayani /.well-known/openid-configuration (tanpa akhiran garis miring).',
  'admin.auth.oidcClientId': 'Client ID',
  'admin.auth.oidcClientSecret': 'Client Secret (opsional untuk klien publik PKCE)',
  'admin.auth.oidcSecretHint':
    'Disimpan terenkripsi AES-256-GCM dan tidak pernah ditampilkan kembali.',
  'admin.auth.oidcIssuerMissing': 'Isi Issuer URL untuk mengaktifkan Generic OIDC.',
  'admin.auth.oidcClientIdMissing': 'Isi Client ID untuk mengaktifkan Generic OIDC.',
  'admin.auth.oidcScopesMissingOpenid': 'Daftar scope wajib menyertakan openid.',
  'admin.auth.oidcTestTitle': 'Uji Koneksi OIDC',
  'admin.auth.oidcTestHint':
    'Memeriksa dokumen OIDC Discovery dan kunci penandatanganan JWKS dari pengaturan tersimpan.',
  'admin.auth.oidcTestAction': 'Uji Koneksi OIDC',
  'admin.auth.oidcTestNeedsIssuer': 'Simpan Issuer URL terlebih dahulu sebelum menguji.',
  'admin.auth.oidcTestSuccess': 'Koneksi OIDC Discovery & JWKS berhasil.',
  'admin.auth.oidcTestFailed': 'Pengujian OIDC gagal.',

  // LDAP / Active Directory settings
  'admin.auth.ldapHeading': 'LDAP / Active Directory',
  'admin.auth.ldapDesc':
    'Izinkan sivitas masuk menggunakan kredensial direktori institusi. Filter pengguna otomatis di-escape untuk mencegah injeksi LDAP.',
  'admin.auth.ldapEnabled': 'Aktifkan LDAP / Active Directory',
  'admin.auth.ldapEnabledHint': 'Menampilkan tab masuk direktori di halaman masuk.',
  'admin.auth.ldapPasswordUnreadable':
    'Kata sandi Bind DN tersimpan tidak dapat didekripsi (mis. karena JWT_SECRET berubah). Isi ulang atau hapus kata sandi tersebut.',
  'admin.auth.ldapHost': 'Host LDAP',
  'admin.auth.ldapPort': 'Port',
  'admin.auth.ldapEncryption': 'Enkripsi koneksi',
  'admin.auth.ldapEncLdaps': 'LDAPS (TLS sejak awal, biasanya port 636)',
  'admin.auth.ldapEncStarttls': 'StartTLS (biasanya port 389)',
  'admin.auth.ldapEncNone': 'Tanpa enkripsi (hanya jaringan lokal terpercaya)',
  'admin.auth.ldapTlsSkipVerify': 'Lewati verifikasi sertifikat TLS',
  'admin.auth.ldapTlsSkipVerifyHint':
    'Aktifkan hanya jika direktori memakai sertifikat self-signed di jaringan internal.',
  'admin.auth.ldapTlsSkipVerifyWarning':
    'Peringatan keamanan: melewati verifikasi sertifikat TLS membuat koneksi rentan terhadap penyadapan Man-in-the-Middle. Gunakan sertifikat CA tepercaya di produksi.',
  'admin.auth.ldapDirectoryHeading': 'Service Bind & Pencarian Direktori',
  'admin.auth.ldapDirectoryDesc':
    'Bind DN opsional untuk pencarian direktori; kredensial pengguna selalu diverifikasi melalui bind ulang memakai DN pengguna.',
  'admin.auth.ldapBindDn': 'Bind DN (opsional)',
  'admin.auth.ldapBindDnHint': 'Kosongkan jika direktori mengizinkan pencarian anonim.',
  'admin.auth.ldapBindPassword': 'Kata sandi Bind DN',
  'admin.auth.ldapBaseDn': 'Base DN',
  'admin.auth.ldapUserFilter': 'Filter pencarian pengguna',
  'admin.auth.ldapUserFilterHint':
    'Wajib memuat placeholder {{username}} yang di-escape otomatis sesuai RFC 4515.',
  'admin.auth.ldapAttrId': 'Atribut ID permanen (fallback ke DN)',
  'admin.auth.ldapAttrUsername': 'Atribut nama pengguna',
  'admin.auth.ldapHostMissing': 'Isi Host LDAP untuk mengaktifkan LDAP.',
  'admin.auth.ldapPortInvalid': 'Port harus bilangan bulat antara 1 dan 65535.',
  'admin.auth.ldapBaseDnMissing': 'Isi Base DN untuk mengaktifkan LDAP.',
  'admin.auth.ldapFilterMissingToken': 'Filter pengguna wajib memuat placeholder {{username}}.',
  'admin.auth.ldapTestTitle': 'Uji Koneksi LDAP',
  'admin.auth.ldapTestHint':
    'Menguji koneksi TCP/TLS, bind service account, dan keterbacaan Base DN dari pengaturan tersimpan.',
  'admin.auth.ldapTestAction': 'Uji Koneksi LDAP',
  'admin.auth.ldapTestNeedsConfig': 'Simpan Host, Base DN, dan filter pengguna dulu sebelum menguji.',
  'admin.auth.ldapTestSuccess': 'Koneksi, bind, dan Base DN LDAP berhasil diverifikasi.',
  'admin.auth.ldapTestFailed': 'Pengujian LDAP gagal.',

  // CAS settings
  'admin.auth.casHeading': 'CAS (Central Authentication Service)',
  'admin.auth.casDesc':
    'Autentikasi kampus terpusat CAS 2.0 / 3.0 dengan validasi tiket server-to-server dan proteksi XML anti-XXE.',
  'admin.auth.casEnabled': 'Aktifkan CAS SSO',
  'admin.auth.casEnabledHint': 'Menampilkan tombol masuk CAS di halaman masuk dan pendaftaran.',
  'admin.auth.casCallbackUri': 'Service Callback URL',
  'admin.auth.casCallbackHint':
    'Daftarkan URL layanan ini pada daftar layanan yang diizinkan di server CAS Anda.',
  'admin.auth.casVersion': 'Versi protokol CAS',
  'admin.auth.casVersion30': 'CAS 3.0 (/p3/serviceValidate + atribut)',
  'admin.auth.casVersion20': 'CAS 2.0 (/serviceValidate)',
  'admin.auth.casBaseUrl': 'CAS Base URL',
  'admin.auth.casBaseUrlHint': 'Contoh: https://sso.kampus.ac.id/cas (tanpa /login).',
  'admin.auth.casBaseUrlMissing': 'Isi CAS Base URL untuk mengaktifkan CAS.',
  'admin.auth.casEmailFallback': 'Domain email cadangan (opsional)',
  'admin.auth.casEmailFallbackHint':
    'Dipakai membentuk <username>@<domain> bila CAS (mis. CAS 2.0) tidak mengirim atribut email.',

  // Approval queue on the user list
  'users.tabsAria': 'Saring pengguna menurut status persetujuan',
  'users.tabAll': 'Semua pengguna',
  'users.tabPending': 'Menunggu persetujuan',
  'users.tabPendingCount': '{count} akun menunggu persetujuan',
  'users.statusPending': 'Menunggu persetujuan',
  'users.statusRejected': 'Ditolak',
  'users.statusUnverified': 'Email belum diverifikasi',
  'users.emailVerified': 'Email terverifikasi',
  'users.emailUnverified': 'Email belum diverifikasi',
  'users.emptyPending': 'Tidak ada akun yang menunggu persetujuan.',
  'users.approve': 'Setujui',
  'users.approveAria': 'Setujui {name}',
  'users.approving': 'Menyetujui…',
  'users.reject': 'Tolak',
  'users.rejectAria': 'Tolak {name}',
  'users.rejecting': 'Menolak…',
  'users.approve.title': 'Setujui tanpa verifikasi email?',
  'users.approve.body':
    '{name} belum membuktikan bahwa {email} miliknya. Jika Anda menyetujui sekarang, alamat itu ditandai terverifikasi atas tanggung jawab Anda.',
  'users.approve.submit': 'Setujui dan tandai terverifikasi',
  'users.approve.error': 'Akun gagal disetujui.',
  'users.approve.done': 'Akun {name} disetujui dan pemberitahuan dikirim ke {email}.',
  'users.approve.doneNoEmail':
    'Akun {name} disetujui, tetapi email pemberitahuan tidak terkirim. Beri tahu pengguna secara langsung.',
  'users.reject.title': 'Tolak pendaftaran',
  'users.reject.body': 'Akun {name} (@{username}) tidak akan dapat masuk.',
  'users.reject.reason': 'Alasan (opsional)',
  'users.reject.reasonPlaceholder': 'Tulis alasan penolakan…',
  'users.reject.reasonHint': 'Dicantumkan dalam email kepada pendaftar.',
  'users.reject.noEmailHint':
    'Hanya tersimpan di portal. Email tidak dikirim karena alamatnya belum diverifikasi.',
  'users.reject.submit': 'Tolak pendaftaran',
  'users.reject.done': 'Pendaftaran {name} ditolak dan pemberitahuan dikirim ke {email}.',
  'users.reject.doneNoEmail': 'Pendaftaran {name} ditolak. Tidak ada email yang dikirim.',
  'users.approval.alreadyDecided':
    'Akun ini sudah disetujui atau ditolak oleh administrator lain. Daftar telah dimuat ulang.',
  'users.approval.gone': 'Akun ini sudah dihapus. Daftar telah dimuat ulang.',
  'users.approval.unverified':
    'Email akun ini belum diverifikasi. Daftar telah dimuat ulang; coba setujui lagi.',
} as const

export type RegistrationTranslationKey = keyof typeof registrationIdMessages
export type RegistrationTranslationDictionary = Readonly<Record<RegistrationTranslationKey, string>>
