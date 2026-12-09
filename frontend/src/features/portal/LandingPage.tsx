import {
  Award,
  BookOpen,
  CalendarDays,
  ClipboardList,
  LogIn,
  Moon,
  Sun,
  Timer,
} from 'lucide-react'
import { useMemo } from 'react'
import { Link } from 'react-router'
import { useHealthQuery } from '../../api/client.ts'
import { CampusStudyDoodle } from '../../components/illustrations/index.ts'
import { BrandLogo } from '../../components/layout/BrandLogo.tsx'
import { Button, StatusIndicator } from '../../components/ui/index.ts'
import { useAuthStore } from '../../core/auth/index.ts'
import { ExtensionSlot } from '../../core/plugins/index.ts'
import { useTheme } from '../../core/theme/index.ts'
import { PublicCatalogSection } from '../courses/components/PublicCatalogSection.tsx'

interface PortalAnnouncement {
  readonly id: string
  readonly dateIso: string
  readonly category: string
  readonly title: string
  readonly summary: string
  readonly highlighted?: boolean
}

interface SemesterMilestone {
  readonly id: string
  readonly dateIso: string
  readonly label: string
  readonly note: string
  readonly active?: boolean
}

interface PortalService {
  readonly id: string
  readonly title: string
  readonly description: string
  readonly icon: typeof BookOpen
}

const PORTAL_ANNOUNCEMENTS: readonly PortalAnnouncement[] = [
  {
    id: 'uas-schedule',
    dateIso: '2026-12-07',
    category: 'Evaluasi',
    title: 'Jadwal Ujian Akhir Semester Ganjil telah diterbitkan',
    summary:
      'Peserta didik dapat memeriksa jadwal ruang dan sesi ujian realtime melalui halaman kelas masing-masing mulai pekan ini.',
    highlighted: true,
  },
  {
    id: 'course-materials',
    dateIso: '2026-12-03',
    category: 'Perkuliahan',
    title: 'Sinkronisasi modul bacaan dan kisi-kisi pekan ke-14',
    summary:
      'Pengajar telah mengunggah ringkasan materi akhir semester serta latihan mandiri pada seluruh mata pelajaran aktif.',
  },
  {
    id: 'exam-readiness',
    dateIso: '2026-11-28',
    category: 'Layanan',
    title: 'Panduan perangkat untuk sesi ujian daring serentak',
    summary:
      'Pastikan peramban mutakhir agar penyimpanan jawaban otomatis berjalan lancar meski koneksi sempat melambat.',
  },
]

const SEMESTER_MILESTONES: readonly SemesterMilestone[] = [
  {
    id: 'week-14',
    dateIso: '2026-12-07',
    label: 'Pekan tenang & bimbingan akhir',
    note: 'Minggu ke-14 dari 16',
    active: true,
  },
  {
    id: 'final-assignments',
    dateIso: '2026-12-11',
    label: 'Batas unggah tugas akhir semester',
    note: 'Pukul 23:59 waktu lokal',
  },
  {
    id: 'final-exams',
    dateIso: '2026-12-14',
    label: 'Pelaksanaan ujian akhir realtime',
    note: '14–19 Desember 2026',
  },
  {
    id: 'grade-release',
    dateIso: '2026-12-28',
    label: 'Penerbitan rekap nilai semester',
    note: 'Tersedia di buku nilai',
  },
]

const PORTAL_SERVICES: readonly PortalService[] = [
  {
    id: 'classes',
    title: 'Kelas',
    description:
      'Ruang belajar terstruktur per mata pelajaran lengkap dengan silabus, bahan bacaan, dan arsip pertemuan.',
    icon: BookOpen,
  },
  {
    id: 'assignments',
    title: 'Tugas',
    description:
      'Pengumpulan berkas atau esai terjadwal dengan catatan revisi langsung serta status ketepatan waktu.',
    icon: ClipboardList,
  },
  {
    id: 'realtime-exams',
    title: 'Ujian Realtime',
    description:
      'Sesi evaluasi berwaktu dengan penyimpanan jawaban otomatis yang tangguh saat lonjakan peserta.',
    icon: Timer,
  },
  {
    id: 'grades',
    title: 'Nilai',
    description:
      'Rekap capaian belajar yang transparan dari bobot tugas hingga ujian akhir dalam satu buku nilai.',
    icon: Award,
  },
]

const ID_DATE_FORMATTER = new Intl.DateTimeFormat('id-ID', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})

function formatIndonesianDate(isoDate: string): string {
  const parsed = new Date(`${isoDate}T00:00:00`)
  if (Number.isNaN(parsed.getTime())) {
    return isoDate
  }
  return ID_DATE_FORMATTER.format(parsed)
}

export function LandingPage() {
  const status = useAuthStore((state) => state.status)
  const { mode, toggleMode, theme } = useTheme()
  const healthQuery = useHealthQuery()

  const institutionName = theme.institution_name.trim() || 'elgo-lms'
  const institutionTagline = theme.institution_tagline?.trim() || 'Portal e-learning akademik'

  const isAuthenticated = status === 'authenticated'
  const ctaHref = isAuthenticated ? '/dashboard' : '/login'
  const ctaLabel = isAuthenticated ? 'Buka Dashboard' : 'Masuk'

  const landingContext = useMemo(
    () => ({
      page: 'portal-landing',
      isAuthenticated,
      themeMode: mode,
    }),
    [isAuthenticated, mode],
  )

  const health = healthQuery.data

  return (
    <div className="flex min-h-screen flex-col bg-bg text-foreground">
      <a
        href="#portal-main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-sm focus:bg-primary focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground"
      >
        Lewati ke konten utama
      </a>

      <header className="sticky top-0 z-30 border-b border-border bg-bg/95 backdrop-blur-xs">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between gap-4 px-5 sm:px-8">
          <Link
            to="/"
            className="rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <BrandLogo subtitle={institutionTagline} />
          </Link>

          <div className="flex items-center gap-2 sm:gap-3">
            <Button
              variant="ghost"
              size="sm"
              onClick={toggleMode}
              aria-label={mode === 'dark' ? 'Beralih ke mode terang' : 'Beralih ke mode gelap'}
              className="gap-1.5"
            >
              {mode === 'dark' ? (
                <Sun className="h-4 w-4" aria-hidden="true" />
              ) : (
                <Moon className="h-4 w-4" aria-hidden="true" />
              )}
              <span className="hidden sm:inline">{mode === 'dark' ? 'Terang' : 'Gelap'}</span>
            </Button>

            <Link
              to={ctaHref}
              className="inline-flex h-9 items-center justify-center gap-2 rounded-sm border border-primary bg-primary px-4 text-sm font-medium text-primary-foreground transition-colors hover:border-primary-hover hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
            >
              <LogIn className="h-4 w-4" aria-hidden="true" />
              <span>{ctaLabel}</span>
            </Link>
          </div>
        </div>
      </header>

      <main id="portal-main" className="flex-1">
        {/* Hero: 2-column responsive editorial opening */}
        <section className="mx-auto max-w-6xl px-5 py-14 sm:px-8 sm:py-20">
          <div className="grid grid-cols-1 items-center gap-10 lg:grid-cols-12 lg:gap-12">
            <div className="space-y-6 lg:col-span-7">
              <div className="inline-flex items-center gap-2 text-sm text-text-muted">
                <span aria-hidden="true" className="h-2 w-2 rounded-full bg-accent" />
                <span>Semester Ganjil 2026/2027</span>
              </div>

              <h1 className="max-w-xl font-display text-3xl leading-[1.15] font-medium tracking-tight text-foreground sm:text-5xl">
                Ruang belajar terpadu untuk seluruh kegiatan akademik.
              </h1>

              <p className="max-w-lg text-base leading-relaxed text-text-muted sm:text-lg">
                Akses bahan ajar, kumpulkan tugas tepat waktu, ikuti ujian realtime yang andal, dan
                pantau perkembangan nilai dalam satu portal institusi yang tenang dan mudah dibaca.
              </p>

              <div className="flex flex-wrap items-center gap-3 pt-1">
                <Link
                  to={ctaHref}
                  className="inline-flex h-10 items-center justify-center gap-2 rounded-sm border border-primary bg-primary px-5 text-sm font-medium text-primary-foreground transition-colors hover:border-primary-hover hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                >
                  <span>{ctaLabel}</span>
                </Link>

                <a
                  href="#pengumuman"
                  className="inline-flex h-10 items-center justify-center rounded-sm border border-border bg-surface px-4 text-sm font-medium text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                >
                  Lihat pengumuman semester
                </a>
              </div>
            </div>

            <div className="lg:col-span-5">
              <CampusStudyDoodle className="mx-auto w-full max-w-md lg:max-w-none" />
            </div>
          </div>
        </section>

        {/* Papan Pengumuman & Agenda Semester Aktif */}
        <section id="pengumuman" className="border-t border-border">
          <div className="mx-auto max-w-6xl px-5 py-14 sm:px-8 sm:py-16">
            <div className="grid grid-cols-1 gap-12 lg:grid-cols-12 lg:gap-12">
              {/* Papan pengumuman akademik */}
              <div className="space-y-6 lg:col-span-7">
                <div className="flex items-baseline justify-between gap-4 border-b border-border pb-3">
                  <h2 className="font-display text-2xl font-medium tracking-tight text-foreground">
                    Pengumuman akademik
                  </h2>
                  <span className="text-xs text-text-muted">Pembaruan resmi portal</span>
                </div>

                <ol className="divide-y divide-border">
                  {PORTAL_ANNOUNCEMENTS.map((item) => (
                    <li key={item.id} className="py-5 first:pt-1 last:pb-0">
                      <article className="flex gap-4">
                        <div className="pt-1.5">
                          <span
                            aria-hidden="true"
                            className={
                              item.highlighted
                                ? 'block h-2 w-2 rounded-full bg-accent'
                                : 'block h-2 w-2 rounded-full bg-border'
                            }
                          />
                        </div>
                        <div className="min-w-0 flex-1 space-y-1.5">
                          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
                            <time dateTime={item.dateIso}>{formatIndonesianDate(item.dateIso)}</time>
                            <span className="text-border" aria-hidden="true">
                              /
                            </span>
                            <span
                              className={
                                item.highlighted
                                  ? 'font-medium text-accent-foreground'
                                  : 'text-text-muted'
                              }
                            >
                              {item.category}
                            </span>
                          </div>
                          <h3 className="text-base font-semibold leading-snug text-foreground">
                            {item.title}
                          </h3>
                          <p className="max-w-2xl text-sm leading-relaxed text-text-muted">
                            {item.summary}
                          </p>
                        </div>
                      </article>
                    </li>
                  ))}
                </ol>
              </div>

              {/* Agenda semester aktif */}
              <aside
                aria-label="Agenda semester aktif"
                className="space-y-6 lg:col-span-5 lg:border-l lg:border-border lg:pl-10"
              >
                <div className="flex items-baseline justify-between gap-4 border-b border-border pb-3">
                  <h2 className="flex items-center gap-2 font-display text-2xl font-medium tracking-tight text-foreground">
                    <CalendarDays className="h-5 w-5 text-accent" aria-hidden="true" />
                    <span>Agenda semester</span>
                  </h2>
                  <span className="text-xs tabular-nums text-text-muted">Pekan 14 / 16</span>
                </div>

                {/* Progress bar semester dengan aksen hangat */}
                <div className="space-y-2">
                  <div className="flex items-center justify-between text-xs text-text-muted">
                    <span>Progres kalender berjalan</span>
                    <span className="font-mono tabular-nums text-foreground">87%</span>
                  </div>
                  <div
                    role="progressbar"
                    aria-label="Progres semester aktif"
                    aria-valuenow={87}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    className="h-1.5 w-full overflow-hidden rounded-full bg-surface-muted"
                  >
                    <div className="h-full w-[87%] rounded-full bg-accent" />
                  </div>
                </div>

                <ol className="divide-y divide-border">
                  {SEMESTER_MILESTONES.map((milestone) => (
                    <li
                      key={milestone.id}
                      className="flex items-start justify-between gap-4 py-3.5 first:pt-1 last:pb-0"
                    >
                      <div className="min-w-0 space-y-0.5">
                        <p className="text-sm font-medium text-foreground">{milestone.label}</p>
                        <p className="text-xs text-text-muted">{milestone.note}</p>
                      </div>
                      <time
                        dateTime={milestone.dateIso}
                        className={
                          milestone.active
                            ? 'shrink-0 rounded-sm bg-accent-soft px-2 py-0.5 text-xs font-medium text-accent-foreground'
                            : 'shrink-0 text-xs text-text-muted'
                        }
                      >
                        {formatIndonesianDate(milestone.dateIso)}
                      </time>
                    </li>
                  ))}
                </ol>
              </aside>
            </div>
          </div>
        </section>

        <PublicCatalogSection />

        {/* Ringkasan layanan portal — hairline ledger, zero nested cards */}
        <section className="border-t border-border">
          <div className="mx-auto max-w-6xl px-5 py-14 sm:px-8 sm:py-16">
            <div className="max-w-xl space-y-2">
              <h2 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
                Layanan utama portal
              </h2>
              <p className="text-sm leading-relaxed text-text-muted sm:text-base">
                Dirancang untuk ritme belajar harian di sekolah maupun kampus, dari penyampaian
                materi hingga penilaian akhir.
              </p>
            </div>

            <div className="mt-10 grid grid-cols-1 gap-x-8 gap-y-8 sm:grid-cols-2 lg:grid-cols-4">
              {PORTAL_SERVICES.map((service) => {
                const Icon = service.icon
                return (
                  <div
                    key={service.id}
                    className="space-y-3 border-t border-border pt-5"
                  >
                    <span
                      aria-hidden="true"
                      className="inline-flex h-9 w-9 items-center justify-center rounded-sm bg-accent-soft text-accent-foreground"
                    >
                      <Icon className="h-4 w-4" />
                    </span>
                    <h3 className="text-base font-semibold text-foreground">{service.title}</h3>
                    <p className="text-sm leading-relaxed text-text-muted">{service.description}</p>
                  </div>
                )
              })}
            </div>
          </div>
        </section>

        {/* Slot untuk bagian portal tambahan dari plugin */}
        <ExtensionSlot
          name="portal.landing.sections"
          context={landingContext}
          className="mx-auto max-w-6xl border-t border-border px-5 py-14 sm:px-8 sm:py-16"
        />
      </main>

      {/* Footer tenang */}
      <footer className="border-t border-border bg-surface">
        <div className="mx-auto flex max-w-6xl flex-col justify-between gap-4 px-5 py-6 text-xs text-text-muted sm:flex-row sm:items-center sm:px-8">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span translate="no" className="font-display text-sm font-semibold text-foreground">
              {institutionName}
            </span>
            <span className="text-border" aria-hidden="true">
              |
            </span>
            <span>{theme.institution_tagline?.trim() || 'Portal pembelajaran daring institusi'}</span>
          </div>

          <div aria-live="polite" className="flex items-center gap-2">
            <span>Status layanan:</span>
            {healthQuery.isPending ? (
              <StatusIndicator label="Memeriksa…" tone="neutral" variant="quiet" />
            ) : healthQuery.isError ? (
              <StatusIndicator label="Tidak terhubung" tone="warning" variant="quiet" />
            ) : health !== undefined ? (
              <StatusIndicator
                label={health.status === 'ok' ? 'Operasional' : 'Terbatas'}
                tone={health.status === 'ok' ? 'success' : 'warning'}
                variant={health.status === 'ok' ? 'quiet' : 'badge'}
              />
            ) : null}
          </div>
        </div>
      </footer>
    </div>
  )
}
