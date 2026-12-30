import {
  Award,
  BookOpen,
  CalendarDays,
  ClipboardList,
  Compass,
  LayoutDashboard,
  LogIn,
  Pencil,
  Plus,
  Timer,
} from 'lucide-react'
import { Link } from 'react-router'
import { CampusStudyDoodle } from '../../../components/illustrations/index.ts'
import { AcademicTermBadge } from '../../../components/layout/AcademicTermBadge.tsx'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { buttonClassName, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { PublicCatalogSection } from '../../courses/components/PublicCatalogSection.tsx'
import { usePortalAgendaQuery } from '../hooks/usePortalQueries.ts'
import {
  ADMIN_PORTAL_AGENDA_ROUTE,
  ADMIN_PORTAL_ANNOUNCEMENTS_ROUTE,
  NEW_PORTAL_AGENDA_ROUTE,
  NEW_PORTAL_ANNOUNCEMENT_ROUTE,
} from '../utils/routes.ts'
import { AgendaList } from './AgendaList.tsx'
import { AnnouncementList } from './AnnouncementList.tsx'
import type { LandingContext } from './landingContext.ts'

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

const ANNOUNCEMENTS_SHOWN = 5
const AGENDA_ITEMS_SHOWN = 6

/**
 * The built-in home page, shown while no layout of the builder is published.
 * modules/site/homepage_default.go describes it as a layout, with the same texts.
 */
export function DefaultHomepage({ context }: { readonly context: LandingContext }) {
  const { t, formatNumber } = useI18n()
  const returnTo = useReturnToState()
  // The heading counts what the list below it shows: the same query.
  const agendaQuery = usePortalAgendaQuery({ limit: AGENDA_ITEMS_SHOWN, offset: 0, upcoming: true })
  const totalUpcomingAgenda = agendaQuery.data?.total ?? 0
  const { isAuthenticated, editMode: effectiveEditMode } = context

  return (
    <>
      {/* Hero: Warm Studio Campus 2-column opening */}
      <section className="mx-auto w-full max-w-6xl px-5 py-14 sm:px-8 sm:py-20">
        <div className="grid grid-cols-1 items-center gap-10 lg:grid-cols-12 lg:gap-12">
          <div className="space-y-6 lg:col-span-7">
            <AcademicTermBadge variant="pill" />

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
                    context={context}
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

              <AnnouncementList limit={ANNOUNCEMENTS_SHOWN} editable={effectiveEditMode} />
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
                    context={context}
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

              <AgendaList limit={AGENDA_ITEMS_SHOWN} editable={effectiveEditMode} />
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
    </>
  )
}
