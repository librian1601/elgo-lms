import {
  Award,
  BookOpen,
  CalendarDays,
  ClipboardList,
  Compass,
  Globe,
  LayoutDashboard,
  LogIn,
  Palette,
  Pencil,
  Timer,
} from 'lucide-react'
import { useMemo } from 'react'
import { Link } from 'react-router'
import { useHealthQuery } from '../../api/client.ts'
import { CampusStudyDoodle } from '../../components/illustrations/index.ts'
import { SourceAttribution } from '../../components/layout/SourceAttribution.tsx'
import { Button, StatusIndicator, buttonClassName, cn } from '../../components/ui/index.ts'
import { useAuthStore } from '../../core/auth/index.ts'
import { useEditMode } from '../../core/editmode/index.ts'
import { useI18n } from '../../core/i18n/index.ts'
import type { TranslationKey } from '../../core/i18n/index.ts'
import { ExtensionSlot } from '../../core/plugins/index.ts'
import { useTheme } from '../../core/theme/index.ts'
import { PublicCatalogSection } from '../courses/components/PublicCatalogSection.tsx'

interface PortalAnnouncementDef {
  readonly id: string
  readonly dateIso: string
  readonly categoryKey: TranslationKey
  readonly titleKey: TranslationKey
  readonly summaryKey: TranslationKey
  readonly highlighted?: boolean
}

interface SemesterMilestoneDef {
  readonly id: string
  readonly dateIso: string
  readonly labelKey: TranslationKey
  readonly noteKey: TranslationKey
  readonly active?: boolean
}

interface PortalServiceDef {
  readonly id: string
  readonly titleKey: TranslationKey
  readonly descKey: TranslationKey
  readonly icon: typeof BookOpen
  readonly tintClass: string
}

const PORTAL_ANNOUNCEMENTS: readonly PortalAnnouncementDef[] = [
  {
    id: 'uas-schedule',
    dateIso: '2026-12-07',
    categoryKey: 'home.announcement1Category',
    titleKey: 'home.announcement1Title',
    summaryKey: 'home.announcement1Summary',
    highlighted: true,
  },
  {
    id: 'course-materials',
    dateIso: '2026-12-03',
    categoryKey: 'home.announcement2Category',
    titleKey: 'home.announcement2Title',
    summaryKey: 'home.announcement2Summary',
  },
  {
    id: 'exam-readiness',
    dateIso: '2026-11-28',
    categoryKey: 'home.announcement3Category',
    titleKey: 'home.announcement3Title',
    summaryKey: 'home.announcement3Summary',
  },
]

const SEMESTER_MILESTONES: readonly SemesterMilestoneDef[] = [
  {
    id: 'week-14',
    dateIso: '2026-12-07',
    labelKey: 'home.milestone1Label',
    noteKey: 'home.milestone1Note',
    active: true,
  },
  {
    id: 'final-assignments',
    dateIso: '2026-12-11',
    labelKey: 'home.milestone2Label',
    noteKey: 'home.milestone2Note',
  },
  {
    id: 'final-exams',
    dateIso: '2026-12-14',
    labelKey: 'home.milestone3Label',
    noteKey: 'home.milestone3Note',
  },
  {
    id: 'grade-release',
    dateIso: '2026-12-28',
    labelKey: 'home.milestone4Label',
    noteKey: 'home.milestone4Note',
  },
]

const PORTAL_SERVICES: readonly PortalServiceDef[] = [
  {
    id: 'classes',
    titleKey: 'home.serviceClassesTitle',
    descKey: 'home.serviceClassesDesc',
    icon: BookOpen,
    tintClass: 'bg-activity-page-bg text-activity-page-fg',
  },
  {
    id: 'assignments',
    titleKey: 'home.serviceAssignmentsTitle',
    descKey: 'home.serviceAssignmentsDesc',
    icon: ClipboardList,
    tintClass: 'bg-activity-assignment-bg text-activity-assignment-fg',
  },
  {
    id: 'realtime-exams',
    titleKey: 'home.serviceExamsTitle',
    descKey: 'home.serviceExamsDesc',
    icon: Timer,
    tintClass: 'bg-activity-quiz-bg text-activity-quiz-fg',
  },
  {
    id: 'grades',
    titleKey: 'home.serviceGradesTitle',
    descKey: 'home.serviceGradesDesc',
    icon: Award,
    tintClass: 'bg-activity-resource-bg text-activity-resource-fg',
  },
]

export function LandingPage() {
  const status = useAuthStore((state) => state.status)
  const { mode, theme } = useTheme()
  const { t, formatDate } = useI18n()
  const { effectiveEditMode } = useEditMode()
  const healthQuery = useHealthQuery()

  const institutionName = theme.institution_name.trim() || 'elgo-lms'
  const isAuthenticated = status === 'authenticated'

  const landingContext = useMemo(
    () => ({
      page: 'portal-landing',
      isAuthenticated,
      themeMode: mode,
      editMode: effectiveEditMode,
    }),
    [effectiveEditMode, isAuthenticated, mode],
  )

  const health = healthQuery.data

  return (
    <div className="flex flex-1 flex-col bg-bg text-foreground">
      {effectiveEditMode && (
        <div role="region" aria-label={t('home.editModeTitle')} className="border-b border-border bg-accent-soft">
          <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-5 py-3 sm:px-8">
            <div className="flex min-w-0 items-center gap-2.5 text-accent-foreground">
              <Pencil className="h-4 w-4 shrink-0" aria-hidden="true" />
              <div className="min-w-0">
                <p className="text-sm font-semibold">{t('home.editModeTitle')}</p>
                <p className="text-xs">{t('home.editModeSubtitle')}</p>
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Link to="/admin/theme" className={buttonClassName('secondary', 'sm')}>
                <Palette className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('home.editModeThemeShortcut')}</span>
              </Link>
              <Link to="/admin/general" className={buttonClassName('secondary', 'sm')}>
                <Globe className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('home.editModeSiteShortcut')}</span>
              </Link>
              <ExtensionSlot name="portal.landing.editActions" context={landingContext} />
            </div>
          </div>
        </div>
      )}

      {/* Hero: Warm Studio Campus 2-column opening */}
      <section className="mx-auto w-full max-w-6xl px-5 py-14 sm:px-8 sm:py-20">
        <div className="grid grid-cols-1 items-center gap-10 lg:grid-cols-12 lg:gap-12">
          <div className="space-y-6 lg:col-span-7">
            <div className="inline-flex items-center gap-2 rounded-sm border border-border bg-surface px-3 py-1 text-xs font-medium text-text-muted shadow-sm">
              <span aria-hidden="true" className="h-2 w-2 rounded-full bg-accent" />
              <span>{t('home.semesterLabel')}</span>
            </div>

            <h1 className="max-w-xl font-display text-3xl leading-[1.15] font-medium tracking-tight text-foreground sm:text-5xl">
              {t('home.heroTitle')}
            </h1>

            <p className="max-w-lg text-base leading-relaxed text-text-muted sm:text-lg">
              {t('home.heroSubtitle')}
            </p>

            <div className="flex flex-wrap items-center gap-3 pt-1">
              {isAuthenticated ? (
                <>
                  <Link
                    to="/dashboard"
                    className="inline-flex h-10 items-center justify-center gap-2 rounded-sm border border-primary bg-primary px-5 text-sm font-medium text-primary-foreground shadow-sm transition-colors hover:border-primary-hover hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                  >
                    <LayoutDashboard className="h-4 w-4" aria-hidden="true" />
                    <span>{t('home.openDashboard')}</span>
                  </Link>

                  <Link
                    to="/my-courses"
                    className="inline-flex h-10 items-center justify-center gap-2 rounded-sm border border-border bg-surface px-4 text-sm font-medium text-foreground shadow-sm transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                  >
                    <BookOpen className="h-4 w-4 text-primary" aria-hidden="true" />
                    <span>{t('home.openMyCourses')}</span>
                  </Link>
                </>
              ) : (
                <>
                  <Link
                    to="/login"
                    className="inline-flex h-10 items-center justify-center gap-2 rounded-sm border border-primary bg-primary px-5 text-sm font-medium text-primary-foreground shadow-sm transition-colors hover:border-primary-hover hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                  >
                    <LogIn className="h-4 w-4" aria-hidden="true" />
                    <span>{t('home.signIn')}</span>
                  </Link>

                  <Link
                    to="/courses"
                    className="inline-flex h-10 items-center justify-center gap-2 rounded-sm border border-border bg-surface px-4 text-sm font-medium text-foreground shadow-sm transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                  >
                    <Compass className="h-4 w-4 text-primary" aria-hidden="true" />
                    <span>{t('home.browseCatalog')}</span>
                  </Link>
                </>
              )}

              <a
                href="#pengumuman"
                className="inline-flex h-10 items-center justify-center rounded-sm px-3 text-sm font-medium text-text-muted transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
              >
                {t('home.viewAnnouncements')}
              </a>
            </div>
          </div>

          <div className="lg:col-span-5">
            <CampusStudyDoodle className="mx-auto w-full max-w-md lg:max-w-none" />
          </div>
        </div>
      </section>

      {/* Featured Public Catalog with Deterministic CourseCover Cards */}
      <PublicCatalogSection />

      {/* Announcements & Active Semester Agenda — Tactile Elevated Cards on Studio Canvas */}
      <section id="pengumuman" className="border-t border-border">
        <div className="mx-auto max-w-6xl px-5 py-14 sm:px-8 sm:py-16">
          <div className="grid grid-cols-1 gap-6 lg:grid-cols-12 lg:items-start">
            <div className="space-y-5 rounded-md border border-border bg-surface p-6 shadow-card sm:p-7 lg:col-span-7">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border pb-3">
                <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                  <h2 className="font-display text-2xl font-medium tracking-tight text-foreground">
                    {t('home.announcementsTitle')}
                  </h2>
                  <span className="text-xs text-text-muted">{t('home.announcementsSubtitle')}</span>
                </div>
                {effectiveEditMode && (
                  <ExtensionSlot
                    name="portal.announcements.editActions"
                    context={landingContext}
                    fallback={
                      <Button
                        variant="secondary"
                        size="sm"
                        disabled
                        title={t('home.editModeComingSoonHint')}
                      >
                        <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('home.editModeManageAnnouncements')}</span>
                      </Button>
                    }
                  />
                )}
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
                          <time dateTime={item.dateIso}>
                            {formatDate(`${item.dateIso}T00:00:00`)}
                          </time>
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
                            {t(item.categoryKey)}
                          </span>
                        </div>
                        <h3 className="text-base font-semibold leading-snug text-foreground">
                          {t(item.titleKey)}
                        </h3>
                        <p className="max-w-2xl text-sm leading-relaxed text-text-muted">
                          {t(item.summaryKey)}
                        </p>
                      </div>
                    </article>
                  </li>
                ))}
              </ol>
            </div>

            <aside
              aria-label={t('home.agendaTitle')}
              className="space-y-5 rounded-md border border-border bg-surface p-6 shadow-card sm:p-7 lg:col-span-5"
            >
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border pb-3">
                <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                  <h2 className="flex items-center gap-2 font-display text-2xl font-medium tracking-tight text-foreground">
                    <CalendarDays className="h-5 w-5 text-accent" aria-hidden="true" />
                    <span>{t('home.agendaTitle')}</span>
                  </h2>
                  <span className="text-xs tabular-nums text-text-muted">
                    {t('home.weekProgress')}
                  </span>
                </div>
                {effectiveEditMode && (
                  <ExtensionSlot
                    name="portal.agenda.editActions"
                    context={landingContext}
                    fallback={
                      <Button
                        variant="secondary"
                        size="sm"
                        disabled
                        title={t('home.editModeComingSoonHint')}
                      >
                        <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('home.editModeManageAgenda')}</span>
                      </Button>
                    }
                  />
                )}
              </div>

              <div className="space-y-2">
                <div className="flex items-center justify-between text-xs text-text-muted">
                  <span>{t('home.calendarProgress')}</span>
                  <span className="font-mono tabular-nums text-foreground">87%</span>
                </div>
                <div
                  role="progressbar"
                  aria-label={t('home.calendarProgressAria')}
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
                      <p className="text-sm font-medium text-foreground">
                        {t(milestone.labelKey)}
                      </p>
                      <p className="text-xs text-text-muted">{t(milestone.noteKey)}</p>
                    </div>
                    <time
                      dateTime={milestone.dateIso}
                      className={
                        milestone.active
                          ? 'shrink-0 rounded-sm bg-accent-soft px-2 py-0.5 text-xs font-medium text-accent-foreground'
                          : 'shrink-0 text-xs text-text-muted'
                      }
                    >
                      {formatDate(`${milestone.dateIso}T00:00:00`)}
                    </time>
                  </li>
                ))}
              </ol>
            </aside>
          </div>
        </div>
      </section>

      {/* Core Portal Services — Tactile Cards with Activity Soft Tints */}
      <section className="border-t border-border">
        <div className="mx-auto max-w-6xl px-5 py-14 sm:px-8 sm:py-16">
          <div className="max-w-xl space-y-2">
            <h2 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
              {t('home.servicesTitle')}
            </h2>
            <p className="text-sm leading-relaxed text-text-muted sm:text-base">
              {t('home.servicesSubtitle')}
            </p>
          </div>

          <div className="mt-9 grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-4">
            {PORTAL_SERVICES.map((service) => {
              const Icon = service.icon
              return (
                <article
                  key={service.id}
                  className={cn(
                    'space-y-3 rounded-md border border-border bg-surface p-5 shadow-card',
                    'transition-[transform,box-shadow] duration-150 motion-reduce:transition-none hover:-translate-y-0.5 hover:shadow-card-hover',
                  )}
                >
                  <span
                    aria-hidden="true"
                    className={cn(
                      'inline-flex h-9 w-9 items-center justify-center rounded-sm',
                      service.tintClass,
                    )}
                  >
                    <Icon className="h-4 w-4" />
                  </span>
                  <h3 className="text-base font-semibold text-foreground">
                    {t(service.titleKey)}
                  </h3>
                  <p className="text-sm leading-relaxed text-text-muted">{t(service.descKey)}</p>
                </article>
              )
            })}
          </div>
        </div>
      </section>

      <ExtensionSlot
        name="portal.landing.sections"
        context={landingContext}
        className="mx-auto w-full max-w-6xl border-t border-border px-5 py-14 sm:px-8 sm:py-16"
      />

      {/* Calm Footer */}
      <footer className="mt-auto border-t border-border bg-surface">
        <div className="mx-auto flex max-w-6xl flex-col justify-between gap-4 px-5 py-6 text-xs text-text-muted sm:flex-row sm:items-center sm:px-8">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span translate="no" className="font-display text-sm font-semibold text-foreground">
              {institutionName}
            </span>
            <span className="text-border" aria-hidden="true">
              |
            </span>
            <span>{theme.institution_tagline?.trim() || t('home.footerTagline')}</span>
          </div>

          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <div aria-live="polite" className="flex items-center gap-2">
              <span>{t('home.serviceStatus')}</span>
              {healthQuery.isPending ? (
                <StatusIndicator label={t('home.statusChecking')} tone="neutral" variant="quiet" />
              ) : healthQuery.isError ? (
                <StatusIndicator
                  label={t('home.statusUnavailable')}
                  tone="warning"
                  variant="quiet"
                />
              ) : health !== undefined ? (
                <StatusIndicator
                  label={
                    health.status === 'ok' ? t('home.statusOperational') : t('home.statusDegraded')
                  }
                  tone={health.status === 'ok' ? 'success' : 'warning'}
                  variant={health.status === 'ok' ? 'quiet' : 'badge'}
                />
              ) : null}
            </div>

            <span className="hidden text-border sm:inline" aria-hidden="true">
              |
            </span>

            <SourceAttribution />
          </div>
        </div>
      </footer>
    </div>
  )
}
