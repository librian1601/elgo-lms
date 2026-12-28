import {
  Award,
  BookOpen,
  CalendarDays,
  ClipboardList,
  Compass,
  Globe,
  LayoutDashboard,
  LogIn,
  MapPin,
  Megaphone,
  Palette,
  Pencil,
  Pin,
  Plus,
  Timer,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useHealthQuery } from '../../api/client.ts'
import { CampusStudyDoodle } from '../../components/illustrations/index.ts'
import { SourceAttribution } from '../../components/layout/SourceAttribution.tsx'
import { LegalLinks } from '../legal/components/LegalLinks.tsx'
import { useReturnToState } from '../../components/layout/formPageNavigation.ts'
import { SafeContent } from '../../components/ui/SafeContent.tsx'
import { StatusIndicator, buttonClassName, cn } from '../../components/ui/index.ts'
import { useAuthStore } from '../../core/auth/index.ts'
import { useEditMode } from '../../core/editmode/index.ts'
import { useI18n } from '../../core/i18n/index.ts'
import type { TranslationKey } from '../../core/i18n/index.ts'
import { ExtensionSlot } from '../../core/plugins/index.ts'
import { useTheme } from '../../core/theme/index.ts'
import { GENERAL_LANGUAGE_ROUTE, THEME_ROUTE } from '../admin/utils/routes.ts'
import { ErrorNotice } from '../courses/components/Feedback.tsx'
import { PublicCatalogSection } from '../courses/components/PublicCatalogSection.tsx'
import { toFormError } from '../courses/utils/format.ts'
import {
  usePortalAgendaQuery,
  usePortalAnnouncementsQuery,
} from './hooks/usePortalQueries.ts'
import type { PortalAgendaItem } from './types.ts'
import { isAgendaOngoing, localDateKeyOf } from './utils/portalDraft.ts'
import {
  ADMIN_PORTAL_AGENDA_ROUTE,
  ADMIN_PORTAL_ANNOUNCEMENTS_ROUTE,
  ADMIN_PORTAL_ROUTE,
  NEW_PORTAL_AGENDA_ROUTE,
  NEW_PORTAL_ANNOUNCEMENT_ROUTE,
  editPortalAgendaRoute,
  editPortalAnnouncementRoute,
} from './utils/routes.ts'

interface PortalServiceDef {
  readonly id: string
  readonly titleKey: TranslationKey
  readonly descKey: TranslationKey
  readonly icon: typeof BookOpen
  readonly tintClass: string
}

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

const LANDING_ANNOUNCEMENTS_PARAMS = { limit: 5, offset: 0 } as const
const LANDING_AGENDA_PARAMS = { limit: 6, offset: 0, upcoming: true } as const

function formatAgendaDateBadge(
  item: PortalAgendaItem,
  formatDate: (value: Date | string, options?: Intl.DateTimeFormatOptions) => string,
  t: (key: TranslationKey, vars?: Record<string, string | number>) => string,
): string {
  const startDate = new Date(item.starts_at)
  const startShort = formatDate(startDate, { day: 'numeric', month: 'short' })
  if (item.ends_at === undefined) {
    return startShort
  }
  const endDate = new Date(item.ends_at)
  if (Number.isNaN(endDate.getTime()) || localDateKeyOf(startDate) === localDateKeyOf(endDate)) {
    return startShort
  }
  const endShort = formatDate(endDate, { day: 'numeric', month: 'short' })
  return t('portal.agenda.dateRange', { start: startShort, end: endShort })
}

export function LandingPage() {
  const status = useAuthStore((state) => state.status)
  const { mode, theme } = useTheme()
  const { t, locale, formatDate, formatNumber } = useI18n()
  const { effectiveEditMode } = useEditMode()
  const returnTo = useReturnToState()
  const healthQuery = useHealthQuery()
  const announcementsQuery = usePortalAnnouncementsQuery(LANDING_ANNOUNCEMENTS_PARAMS)
  const agendaQuery = usePortalAgendaQuery(LANDING_AGENDA_PARAMS)
  const [renderedAtMs] = useState(() => Date.now())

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
  const announcements = announcementsQuery.data?.items ?? []
  const agendaItems = agendaQuery.data?.items ?? []
  const totalUpcomingAgenda = agendaQuery.data?.total ?? 0

  return (
    <div className="flex flex-1 flex-col bg-bg text-foreground">
      {effectiveEditMode && (
        <div
          role="region"
          aria-label={t('home.editModeTitle')}
          className="border-b border-border bg-accent-soft"
        >
          <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-5 py-3 sm:px-8">
            <div className="flex min-w-0 items-center gap-2.5 text-accent-foreground">
              <Pencil className="h-4 w-4 shrink-0" aria-hidden="true" />
              <div className="min-w-0">
                <p className="text-sm font-semibold">{t('home.editModeTitle')}</p>
                <p className="text-xs">{t('home.editModeSubtitle')}</p>
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Link to={ADMIN_PORTAL_ROUTE} className={buttonClassName('secondary', 'sm')}>
                <Megaphone className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('home.editModePortalShortcut')}</span>
              </Link>
              <Link to={THEME_ROUTE} className={buttonClassName('secondary', 'sm')}>
                <Palette className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('home.editModeThemeShortcut')}</span>
              </Link>
              <Link to={GENERAL_LANGUAGE_ROUTE} className={buttonClassName('secondary', 'sm')}>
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

      {/* Live Announcements & Academic Agenda from PostgreSQL */}
      <section id="pengumuman" className="border-t border-border">
        <div className="mx-auto max-w-6xl px-5 py-14 sm:px-8 sm:py-16">
          <div className="grid grid-cols-1 gap-6 lg:grid-cols-12 lg:items-start">
            {/* Announcements Column */}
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
                      <div className="flex flex-wrap items-center gap-1.5">
                        <Link
                          to={NEW_PORTAL_ANNOUNCEMENT_ROUTE}
                          state={returnTo}
                          className={buttonClassName('primary', 'sm')}
                        >
                          <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{t('portal.announcements.newAction')}</span>
                        </Link>
                        <Link
                          to={ADMIN_PORTAL_ANNOUNCEMENTS_ROUTE}
                          className={buttonClassName('secondary', 'sm')}
                        >
                          <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{t('home.editModeManageAnnouncements')}</span>
                        </Link>
                      </div>
                    }
                  />
                )}
              </div>

              {announcementsQuery.isPending ? (
                <div role="status" aria-live="polite" className="divide-y divide-border">
                  {Array.from({ length: 3 }, (_, idx) => (
                    <div key={idx} className="space-y-2 py-4 first:pt-1 last:pb-0">
                      <div className="h-3 w-28 animate-pulse rounded-sm bg-surface-muted" />
                      <div className="h-5 w-3/4 animate-pulse rounded-sm bg-surface-muted" />
                      <div className="h-4 w-full animate-pulse rounded-sm bg-surface-muted" />
                    </div>
                  ))}
                  <span className="sr-only">{t('portal.announcements.loading')}</span>
                </div>
              ) : announcementsQuery.isError ? (
                <ErrorNotice
                  message={toFormError(announcementsQuery.error, {}, {}, locale).message}
                  onRetry={() => void announcementsQuery.refetch()}
                />
              ) : announcements.length === 0 ? (
                <div className="space-y-3 py-6">
                  <p className="text-sm font-medium text-foreground">
                    {t('portal.announcements.emptyTitle')}
                  </p>
                  <p className="max-w-prose text-sm text-text-muted">
                    {t('portal.announcements.emptyBody')}
                  </p>
                  {effectiveEditMode && (
                    <div className="pt-1">
                      <Link
                        to={NEW_PORTAL_ANNOUNCEMENT_ROUTE}
                        state={returnTo}
                        className={buttonClassName('primary', 'sm')}
                      >
                        <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('portal.admin.createAnnouncement')}</span>
                      </Link>
                    </div>
                  )}
                </div>
              ) : (
                <ol className="divide-y divide-border">
                  {announcements.map((item) => {
                    const displayDate = item.published_at ?? item.created_at
                    return (
                      <li key={item.id} className="py-5 first:pt-1 last:pb-0">
                        <article className="flex gap-4">
                          <div className="pt-1.5">
                            <span
                              aria-hidden="true"
                              className={
                                item.pinned
                                  ? 'block h-2 w-2 rounded-full bg-accent'
                                  : 'block h-2 w-2 rounded-full bg-border'
                              }
                            />
                          </div>
                          <div className="min-w-0 flex-1 space-y-1.5">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
                                <time dateTime={displayDate}>{formatDate(displayDate)}</time>
                                {item.pinned && (
                                  <>
                                    <span className="text-border" aria-hidden="true">
                                      /
                                    </span>
                                    <span className="inline-flex items-center gap-1 font-medium text-accent-foreground">
                                      <Pin className="h-3 w-3" aria-hidden="true" />
                                      <span>{t('portal.announcements.pinnedBadge')}</span>
                                    </span>
                                  </>
                                )}
                              </div>
                              {effectiveEditMode && (
                                <Link
                                  to={editPortalAnnouncementRoute(item.id)}
                                  state={returnTo}
                                  aria-label={t('portal.announcements.editItemAria', {
                                    title: item.title,
                                  })}
                                  className={buttonClassName('ghost', 'sm')}
                                >
                                  <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                                </Link>
                              )}
                            </div>
                            <h3 className="text-base font-semibold leading-snug wrap-anywhere text-foreground">
                              {item.title}
                            </h3>
                            <SafeContent
                              content={item.body_html}
                              format="html"
                              className="text-sm leading-relaxed text-text-muted"
                            />
                          </div>
                        </article>
                      </li>
                    )
                  })}
                </ol>
              )}
            </div>

            {/* Academic Agenda Column */}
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
                    {agendaQuery.data !== undefined
                      ? totalUpcomingAgenda === 1
                        ? t('portal.agenda.upcomingCountOne')
                        : t('portal.agenda.upcomingCount', {
                            count: formatNumber(totalUpcomingAgenda),
                          })
                      : t('portal.agenda.subtitle')}
                  </span>
                </div>
                {effectiveEditMode && (
                  <ExtensionSlot
                    name="portal.agenda.editActions"
                    context={landingContext}
                    fallback={
                      <div className="flex flex-wrap items-center gap-1.5">
                        <Link
                          to={NEW_PORTAL_AGENDA_ROUTE}
                          state={returnTo}
                          className={buttonClassName('primary', 'sm')}
                        >
                          <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{t('portal.agenda.newAction')}</span>
                        </Link>
                        <Link
                          to={ADMIN_PORTAL_AGENDA_ROUTE}
                          className={buttonClassName('secondary', 'sm')}
                        >
                          <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{t('home.editModeManageAgenda')}</span>
                        </Link>
                      </div>
                    }
                  />
                )}
              </div>

              {agendaQuery.isPending ? (
                <div role="status" aria-live="polite" className="divide-y divide-border">
                  {Array.from({ length: 3 }, (_, idx) => (
                    <div key={idx} className="space-y-1.5 py-3.5 first:pt-1 last:pb-0">
                      <div className="h-4 w-3/4 animate-pulse rounded-sm bg-surface-muted" />
                      <div className="h-3 w-1/2 animate-pulse rounded-sm bg-surface-muted" />
                    </div>
                  ))}
                  <span className="sr-only">{t('portal.agenda.loading')}</span>
                </div>
              ) : agendaQuery.isError ? (
                <ErrorNotice
                  message={toFormError(agendaQuery.error, {}, {}, locale).message}
                  onRetry={() => void agendaQuery.refetch()}
                />
              ) : agendaItems.length === 0 ? (
                <div className="space-y-3 py-6">
                  <p className="text-sm font-medium text-foreground">
                    {t('portal.agenda.emptyTitle')}
                  </p>
                  <p className="text-sm text-text-muted">{t('portal.agenda.emptyBody')}</p>
                  {effectiveEditMode && (
                    <div className="pt-1">
                      <Link
                        to={NEW_PORTAL_AGENDA_ROUTE}
                        state={returnTo}
                        className={buttonClassName('primary', 'sm')}
                      >
                        <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('portal.admin.createAgenda')}</span>
                      </Link>
                    </div>
                  )}
                </div>
              ) : (
                <ol className="divide-y divide-border">
                  {agendaItems.map((item, index) => {
                    const ongoing = isAgendaOngoing(item, renderedAtMs)
                    const highlight = ongoing || index === 0
                    const dateLabel = formatAgendaDateBadge(item, formatDate, t)

                    return (
                      <li
                        key={item.id}
                        className="flex items-start justify-between gap-3 py-3.5 first:pt-1 last:pb-0"
                      >
                        <div className="min-w-0 flex-1 space-y-1">
                          <div className="flex items-start gap-2">
                            <p className="text-sm font-medium leading-snug wrap-anywhere text-foreground">
                              {item.title}
                            </p>
                            {effectiveEditMode && (
                              <Link
                                to={editPortalAgendaRoute(item.id)}
                                state={returnTo}
                                aria-label={t('portal.agenda.editItemAria', { title: item.title })}
                                className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-primary"
                              >
                                <Pencil className="h-3 w-3" aria-hidden="true" />
                              </Link>
                            )}
                          </div>
                          {item.location !== '' && (
                            <p className="flex items-center gap-1 text-xs text-text-muted">
                              <MapPin className="h-3 w-3 shrink-0" aria-hidden="true" />
                              <span className="truncate">{item.location}</span>
                            </p>
                          )}
                          {item.description !== '' && (
                            <p className="line-clamp-2 text-xs leading-relaxed text-text-muted">
                              {item.description}
                            </p>
                          )}
                        </div>
                        <div className="flex shrink-0 flex-col items-end gap-1">
                          <time
                            dateTime={item.starts_at}
                            className={
                              highlight
                                ? 'rounded-sm bg-accent-soft px-2 py-0.5 text-xs font-medium text-accent-foreground'
                                : 'text-xs text-text-muted'
                            }
                          >
                            {dateLabel}
                          </time>
                          {ongoing && (
                            <span className="text-xs font-medium text-accent-foreground">
                              {t('portal.agenda.ongoingLabel')}
                            </span>
                          )}
                        </div>
                      </li>
                    )
                  })}
                </ol>
              )}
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

            <LegalLinks />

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
