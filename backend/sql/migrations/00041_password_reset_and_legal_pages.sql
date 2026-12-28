-- Transactional password reset tokens (modules/iam) and admin-editable legal
-- pages (modules/site).
--
-- password_reset_tokens stores only the SHA-256 hex digest of a 32-byte random
-- token generated via crypto/rand, never the raw secret. Tokens expire after
-- one hour and are single-use (used_at).
--
-- site_legal_pages stores the two public legal documents ('privacy' and
-- 'terms') in Indonesian and English. Content HTML is sanitized via
-- platform/sanitize.HTML on every write. updated_by holds the acting user's
-- UUID without a cross-module foreign key, matching institution_settings and
-- language_packs.

-- +goose Up
CREATE TABLE password_reset_tokens (
    id         UUID PRIMARY KEY,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- SHA-256 hex digest of the 32 random bytes sent in the reset link.
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    metadata   JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE INDEX idx_password_reset_tokens_user_created
    ON password_reset_tokens (user_id, created_at DESC);

CREATE INDEX idx_password_reset_tokens_expires
    ON password_reset_tokens (expires_at);

CREATE TABLE site_legal_pages (
    slug            TEXT PRIMARY KEY CHECK (slug IN ('privacy', 'terms')),
    title_id        TEXT NOT NULL,
    title_en        TEXT NOT NULL,
    content_html_id TEXT NOT NULL,
    content_html_en TEXT NOT NULL,
    updated_by      UUID,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    metadata        JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object')
);

INSERT INTO site_legal_pages (slug, title_id, title_en, content_html_id, content_html_en)
VALUES (
    'privacy',
    'Kebijakan Privasi',
    'Privacy Policy',
    '<h2>Informasi yang Kami Kumpulkan</h2>'
    || '<p>Platform pembelajaran ini menyimpan data akun dan aktivitas belajar yang diperlukan untuk menyelenggarakan perkuliahan, penilaian, serta komunikasi akademik.</p>'
    || '<ul>'
    || '<li><strong>Data profil akun:</strong> nama lengkap, nama pengguna, alamat email, peran, dan preferensi bahasa.</li>'
    || '<li><strong>Aktivitas pembelajaran:</strong> pendaftaran kelas, pengumpulan tugas, pengerjaan kuis, kehadiran, diskusi forum, dan nilai.</li>'
    || '<li><strong>Informasi keamanan teknis:</strong> catatan sesi masuk dan informasi perangkat untuk melindungi keamanan akun Anda.</li>'
    || '</ul>'
    || '<h2>Penggunaan Informasi</h2>'
    || '<p>Informasi digunakan semata-mata untuk menyediakan layanan pembelajaran, memverifikasi akses, mengirim notifikasi sistem yang diperlukan, serta memenuhi kewajiban administrasi akademik.</p>'
    || '<h2>Keamanan &amp; Penyimpanan Data</h2>'
    || '<p>Kata sandi disimpan menggunakan algoritma hash satu arah yang aman. Akses data dibatasi sesuai peran dan kewenangan masing-masing pengguna.</p>'
    || '<h2>Hak Pengguna &amp; Kontak</h2>'
    || '<p>Anda dapat memperbarui informasi profil tertentu melalui halaman profil akun. Untuk pertanyaan terkait privasi atau permintaan pembaruan data, silakan hubungi administrator platform.</p>',
    '<h2>Information We Collect</h2>'
    || '<p>This learning platform stores account details and learning activity records needed to deliver courses, assessments, and academic communication.</p>'
    || '<ul>'
    || '<li><strong>Account profile data:</strong> full name, username, email address, assigned roles, and language preference.</li>'
    || '<li><strong>Learning activity:</strong> course enrolments, assignment submissions, quiz attempts, attendance, forum posts, and grades.</li>'
    || '<li><strong>Technical security records:</strong> session metadata and basic device information used to protect your account.</li>'
    || '</ul>'
    || '<h2>How We Use Information</h2>'
    || '<p>Data is used solely to operate learning services, verify access permissions, deliver essential system emails, and support academic administration.</p>'
    || '<h2>Security &amp; Data Protection</h2>'
    || '<p>Passwords are stored as salted one-way cryptographic hashes. Access to course and user records is restricted by role-based permissions.</p>'
    || '<h2>Your Choices &amp; Contact</h2>'
    || '<p>You may review and update permitted profile details from your account profile page. For privacy inquiries or data requests, please contact your site administrator.</p>'
),
(
    'terms',
    'Syarat Layanan',
    'Terms of Service',
    '<h2>Penerimaan Ketentuan</h2>'
    || '<p>Dengan mengakses atau menggunakan platform pembelajaran ini, Anda menyetujui untuk mematuhi Syarat Layanan ini beserta peraturan akademik yang berlaku.</p>'
    || '<h2>Tanggung Jawab Akun</h2>'
    || '<ul>'
    || '<li>Menjaga kerahasiaan kredensial masuk dan tidak membagikan akun kepada pihak lain.</li>'
    || '<li>Memberikan informasi akun yang akurat serta segera memperbarui kata sandi sementara saat diminta.</li>'
    || '<li>Melaporkan dugaan akses tidak sah kepada pengajar atau administrator.</li>'
    || '</ul>'
    || '<h2>Penggunaan yang Diperbolehkan</h2>'
    || '<p>Platform ini disediakan untuk kegiatan pendidikan dan kolaborasi akademik. Pengguna dilarang mengunggah konten berbahaya, mengganggu integritas ujian, atau mencoba mengakses data di luar kewenangannya.</p>'
    || '<h2>Perubahan Ketentuan</h2>'
    || '<p>Administrator situs dapat memperbarui ketentuan ini sewaktu-waktu. Versi terbaru selalu tersedia pada halaman ini beserta tanggal pembaruannya.</p>',
    '<h2>Acceptance of Terms</h2>'
    || '<p>By accessing or using this learning platform, you agree to comply with these Terms of Service and applicable academic policies.</p>'
    || '<h2>Account Responsibilities</h2>'
    || '<ul>'
    || '<li>Keep your sign-in credentials confidential and do not share your account with others.</li>'
    || '<li>Provide accurate account details and promptly update any temporary password when prompted.</li>'
    || '<li>Report suspected unauthorized access to your instructor or site administrator.</li>'
    || '</ul>'
    || '<h2>Acceptable Use</h2>'
    || '<p>This platform is provided for educational activities and academic collaboration. Users must not upload malicious files, compromise assessment integrity, or attempt unauthorized access to records.</p>'
    || '<h2>Updates to These Terms</h2>'
    || '<p>Site administrators may update these terms from time to time. The latest version is always published on this page with its last-updated timestamp.</p>'
);

-- +goose Down
DROP TABLE IF EXISTS site_legal_pages;
DROP TABLE IF EXISTS password_reset_tokens;
