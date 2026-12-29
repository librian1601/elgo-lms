import { ArrowRight, BookOpen, CalendarDays, Compass, Plus, Users } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { CampusStudyDoodle, WelcomeDeskDoodle } from '../../../components/illustrations/index.ts'
import { AcademicTermBadge } from '../../../components/layout/AcademicTermBadge.tsx'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { MiniAcademicCalendar } from '../../../components/layout/widgets/MiniAcademicCalendarWidget.tsx'
import { StatusIndicator, buttonClassName } from '../../../components/ui/index.ts'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import { CourseCardGrid } from '../../courses/components/CourseCardGrid.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useCategoryNames } from '../../courses/hooks/useCategoryNames.ts'
import { useCanCreateCourse } from '../../courses/hooks/useCoursePermissions.ts'
import { useCategoriesQuery, useMyCoursesQuery } from '../../courses/hooks/useCourseQueries.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { readLastCourse } from '../../courses/utils/lastCourse.ts'
import { COURSE_CREATE_ROUTE } from '../../courses/utils/routes.ts'
import {
  formatCapabilityLabel,
  formatContextTypeLabel,
  formatDomainLabel,
  groupCapabilitiesByDomain,
} from '../utils/formatters.ts'

const DASHBOARD_COURSES_PARAMS = { limit: 6, offset: 0 } as const

function greetingKeyForHour(hour: number): TranslationKey {
  if (hour >= 4 && hour < 11) {
    return 'dashboard.greetingMorning'
  }
  if (hour >= 11 && hour < 15) {
    return 'dashboard.greetingAfternoon'
  }
  if (hour >= 15 && hour < 19) {
    return 'dashboard.greetingEvening'
  }
  return 'dashboard.greetingNight'
}

export function DashboardPage() {
  const user = useAuthStore((state) => state.user)
  const canReadUsers = useHasCapability('user:read')
  const canManageCategories = useHasCapability('category:manage')
  const canCreateCourse = useCanCreateCourse()
  const { mode } = useTheme()
  const { t, locale, formatDate, formatNumber, siteSettings } = useI18n()
  const hasVisibleTerm =
    siteSettings.academic_term.is_visible && siteSettings.academic_term.name.trim() !== ''

  const returnTo = useReturnToState()

  const coursesQuery = useMyCoursesQuery(DASHBOARD_COURSES_PARAMS)
  const categoriesQuery = useCategoriesQuery(canManageCategories)
  const categoryNames = useCategoryNames(categoriesQuery.data?.items)

  const [greetingKey] = useState(() => greetingKeyForHour(new Date().getHours()))
  const userId = user?.id ?? null
  const lastVisited = useMemo(
    () => (userId !== null ? readLastCourse(userId) : null),
    [userId],
  )

  const capabilityGroups = useMemo(
    () => groupCapabilitiesByDomain(user?.capabilities ?? []),
    [user?.capabilities],
  )

  const extensionContext = useMemo(
    () => ({
      page: 'dashboard',
      themeMode: mode,
      userId: user?.id ?? null,
    }),
    [mode, user?.id],
  )

  if (user === null) {
    return null
  }

  const allMyCourses = coursesQuery.data?.items ?? []
  const totalCourses = coursesQuery.data?.total ?? 0
  const activePreviewCourses = allMyCourses.slice(0, 3)

  // Only show the "Continue last course" shortcut when the user has active
  // courses; prefer their own last visited course if it is still in their list.
  const firstCourse = allMyCourses[0]
  const continueTarget =
    firstCourse === undefined
      ? null
      : (lastVisited !== null && allMyCourses.some((course) => course.id === lastVisited.id)
          ? lastVisited
          : { id: firstCourse.id, code: firstCourse.code, title: firstCourse.title })

  const primaryRole = user.roles[0]?.role_name ?? t('nav.memberRoleFallback')

  return (
    <div className="space-y-8">
      {/* Bento Grid: Spotlight (8 cols) + Quick Summary & Mini Calendar (4 cols) */}
      <section className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* Primary Spotlight Card */}
        <div className="flex flex-col justify-between gap-6 rounded-md border border-border bg-surface p-6 shadow-card sm:p-7 lg:col-span-8">
          <div className="flex flex-col justify-between gap-6 sm:flex-row sm:items-center">
            <div className="min-w-0 space-y-3">
              <div className="flex flex-wrap items-center gap-3 text-xs text-text-muted">
                <StatusIndicator
                  label={
                    user.is_active ? t('dashboard.activeAccount') : t('dashboard.inactiveAccount')
                  }
                  tone={user.is_active ? 'success' : 'neutral'}
                  variant="quiet"
                />
                <span aria-hidden="true" className="text-border">
                  /
                </span>
                <span>{primaryRole}</span>
                {hasVisibleTerm && (
                  <>
                    <span aria-hidden="true" className="text-border">
                      /
                    </span>
                    <AcademicTermBadge variant="inline" />
                  </>
                )}
              </div>

              <div className="space-y-1">
                <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
                  {t(greetingKey, { name: user.full_name })}
                </h1>
                <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-text-muted">
                  <span>@{user.username}</span>
                  <span>{user.email}</span>
                </p>
              </div>
            </div>

            <WelcomeDeskDoodle className="hidden w-40 shrink-0 sm:block lg:w-44" />
          </div>

          {/* Balanced Middle Band: Last-Course Resume Strip + Role Summary */}
          <div className="space-y-3">
            {continueTarget !== null && (
              <Link
                to={`/courses/${encodeURIComponent(continueTarget.id)}`}
                className="group flex items-center justify-between gap-4 rounded-sm bg-surface-muted/70 px-4 py-3.5 transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
              >
                <div className="min-w-0 space-y-0.5">
                  <p className="text-xs font-medium text-text-muted">
                    {t('dashboard.continueLastCourse')}
                  </p>
                  <p className="truncate font-display text-base font-medium text-foreground group-hover:text-primary">
                    {continueTarget.title}
                  </p>
                </div>
                <div className="flex shrink-0 items-center gap-2.5">
                  <span
                    translate="no"
                    className="rounded-xs bg-surface px-2 py-0.5 font-mono text-xs text-text-muted tabular-nums"
                  >
                    {continueTarget.code}
                  </span>
                  <ArrowRight
                    className="h-4 w-4 text-text-muted transition-transform group-hover:translate-x-0.5 group-hover:text-primary"
                    aria-hidden="true"
                  />
                </div>
              </Link>
            )}

            {user.roles.length > 0 && (
              <div className="flex flex-wrap items-center gap-2">
                {user.roles.map((role) => (
                  <span
                    key={`${role.role_slug}-${role.context_type}`}
                    className="inline-flex items-center gap-1.5 rounded-sm bg-surface-muted/60 px-2.5 py-1 text-xs text-text-muted"
                  >
                    <span className="font-medium text-foreground">{role.role_name}</span>
                    <span>·</span>
                    <span>{formatContextTypeLabel(role.context_type)}</span>
                  </span>
                ))}
              </div>
            )}
          </div>

          {/* Primary Bento Actions + Continue Last Course */}
          <div className="flex flex-wrap items-center gap-2.5 border-t border-border pt-5">
            {continueTarget !== null ? (
              <Link
                to={`/courses/${encodeURIComponent(continueTarget.id)}`}
                className={buttonClassName('primary')}
                title={continueTarget.title}
              >
                <BookOpen className="h-4 w-4" aria-hidden="true" />
                <span>{t('dashboard.continueCourse', { code: continueTarget.code })}</span>
                <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
              </Link>
            ) : (
              <Link to="/courses" className={buttonClassName('primary')}>
                <Compass className="h-4 w-4" aria-hidden="true" />
                <span>{t('myCourses.browseCatalog')}</span>
              </Link>
            )}

            <Link to="/my-courses" className={buttonClassName('secondary')}>
              <span>{t('dashboard.openMyCourses')}</span>
            </Link>

            <Link to="/calendar" className={buttonClassName('ghost', 'md', 'xl:hidden')}>
              <CalendarDays className="h-4 w-4 text-accent" aria-hidden="true" />
              <span>{t('dashboard.calendarTitle')}</span>
            </Link>

            {canReadUsers && (
              <Link to="/admin/users" className={buttonClassName('ghost')}>
                <Users className="h-4 w-4 text-primary" aria-hidden="true" />
                <span>{t('dashboard.manageUsers')}</span>
              </Link>
            )}
          </div>
        </div>

        {/* Right Bento Card: Compact Metrics + Interactive Mini Academic Calendar */}
        <aside
          aria-label={t('dashboard.calendarTitle')}
          className="space-y-5 rounded-md border border-border bg-surface p-5 shadow-card lg:col-span-4"
        >
          <div className="grid grid-cols-2 divide-x divide-border border-b border-border pb-4">
            <div className="pe-3">
              <p className="text-xs text-text-muted">{t('dashboard.quickSummaryCourses')}</p>
              <p className="mt-0.5 font-display text-2xl font-medium tabular-nums text-foreground">
                {coursesQuery.isPending ? '—' : formatNumber(totalCourses)}
              </p>
            </div>
            <div className="ps-4">
              <p className="text-xs text-text-muted">{t('dashboard.quickSummaryRoles')}</p>
              <p className="mt-0.5 font-display text-2xl font-medium tabular-nums text-foreground">
                {formatNumber(user.roles.length)}
              </p>
            </div>
          </div>

          <div className="space-y-3">
            <h2 className="text-sm font-semibold text-foreground">
              <Link
                to="/calendar"
                className="inline-flex items-center gap-2 rounded-sm transition-colors hover:text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
              >
                <CalendarDays className="h-4 w-4 text-accent" aria-hidden="true" />
                <span>{t('dashboard.calendarTitle')}</span>
              </Link>
            </h2>
            <MiniAcademicCalendar />
          </div>
        </aside>
      </section>

      {/* Active Courses Bento Row (up to 3 CourseCover cards + link to /my-courses) */}
      <section aria-labelledby="dashboard-active-courses" className="space-y-4">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <h2
            id="dashboard-active-courses"
            className="font-display text-xl font-medium tracking-tight text-foreground sm:text-2xl"
          >
            {t('dashboard.activeCoursesTitle')}
          </h2>

          <div className="flex flex-wrap items-center gap-2">
            {canCreateCourse && (
              <Link
                to={COURSE_CREATE_ROUTE}
                state={returnTo}
                className={buttonClassName('secondary', 'sm')}
              >
                <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('myCourses.createCourse')}</span>
              </Link>
            )}
            <Link to="/my-courses" className={buttonClassName('ghost', 'sm')}>
              <span>{t('dashboard.viewAllMyCourses')}</span>
              <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
            </Link>
          </div>
        </div>

        {coursesQuery.isPending ? (
          <p aria-live="polite" className="py-4 text-sm text-text-muted">
            {t('myCourses.loading')}
          </p>
        ) : coursesQuery.isError ? (
          <ErrorNotice
            message={toFormError(coursesQuery.error, {}, {}, locale).message}
            onRetry={() => void coursesQuery.refetch()}
          />
        ) : activePreviewCourses.length === 0 ? (
          <div className="flex flex-col items-center justify-between gap-6 rounded-md border border-border bg-surface p-6 shadow-card sm:flex-row sm:p-8">
            <div className="space-y-2 text-center sm:text-start">
              <h3 className="font-display text-xl font-medium text-foreground">
                {t('dashboard.emptyCoursesTitle')}
              </h3>
              <p className="max-w-md text-sm text-text-muted">{t('dashboard.emptyCoursesBody')}</p>
              <div className="flex flex-wrap items-center justify-center gap-2.5 pt-2 sm:justify-start">
                <Link to="/courses" className={buttonClassName('primary', 'sm')}>
                  <Compass className="h-4 w-4" aria-hidden="true" />
                  <span>{t('myCourses.browseCatalog')}</span>
                </Link>
                {canCreateCourse && (
                  <Link
                    to={COURSE_CREATE_ROUTE}
                    state={returnTo}
                    className={buttonClassName('secondary', 'sm')}
                  >
                    <Plus className="h-4 w-4" aria-hidden="true" />
                    <span>{t('myCourses.createCourse')}</span>
                  </Link>
                )}
              </div>
            </div>
            <CampusStudyDoodle className="w-44 shrink-0 sm:w-52" />
          </div>
        ) : (
          <CourseCardGrid
            courses={activePreviewCourses}
            categoryNames={categoryNames}
            headingLevel="h3"
            showStatus
          />
        )}
      </section>

      {/* Plugin dashboard widgets */}
      <ExtensionSlot
        name="app.dashboard.widgets"
        context={extensionContext}
        className="grid grid-cols-1 gap-6 md:grid-cols-2"
      />

      {/* Roles & Access overview */}
      <section className="grid grid-cols-1 gap-6 border-t border-border pt-7 lg:grid-cols-12">
        <div className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card lg:col-span-5">
          <div className="flex items-baseline justify-between border-b border-border pb-2.5">
            <h2 className="font-display text-lg font-medium tracking-tight text-foreground">
              {t('dashboard.assignedRoles')}
            </h2>
            <span className="text-xs tabular-nums text-text-muted">
              {t(user.roles.length === 1 ? 'dashboard.roleCountOne' : 'dashboard.roleCountMany', {
                count: formatNumber(user.roles.length),
              })}
            </span>
          </div>

          {user.roles.length === 0 ? (
            <p className="text-sm text-text-muted">{t('dashboard.noRoles')}</p>
          ) : (
            <ul className="divide-y divide-border">
              {user.roles.map((assignment) => (
                <li
                  key={assignment.id}
                  className="flex items-start justify-between gap-4 py-3 first:pt-0 last:pb-0"
                >
                  <div className="min-w-0 space-y-0.5">
                    <p className="text-sm font-medium text-foreground">{assignment.role_name}</p>
                    <p className="text-xs text-text-muted">
                      {formatContextTypeLabel(assignment.context_type)}
                    </p>
                  </div>
                  <div className="shrink-0 text-end text-xs text-text-muted">
                    <p>{t('dashboard.assignedOn', { date: formatDate(assignment.created_at) })}</p>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card lg:col-span-7">
          <div className="flex items-baseline justify-between border-b border-border pb-2.5">
            <h2 className="font-display text-lg font-medium tracking-tight text-foreground">
              {t('dashboard.accessPermissions')}
            </h2>
            <span className="text-xs tabular-nums text-text-muted">
              {t('dashboard.grantedCount', { count: formatNumber(user.capabilities.length) })}
            </span>
          </div>

          {capabilityGroups.length === 0 ? (
            <p className="text-sm text-text-muted">{t('dashboard.noPermissions')}</p>
          ) : (
            <dl className="divide-y divide-border">
              {capabilityGroups.map((group) => (
                <div
                  key={group.domain}
                  className="grid grid-cols-1 gap-1.5 py-2.5 first:pt-0 last:pb-0 sm:grid-cols-12 sm:gap-4"
                >
                  <dt className="text-sm font-medium text-foreground sm:col-span-3">
                    {formatDomainLabel(group.domain)}
                  </dt>
                  <dd className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-text-muted sm:col-span-9">
                    {group.capabilities.map((cap) => (
                      <span key={cap} title={cap}>
                        {formatCapabilityLabel(cap)}
                      </span>
                    ))}
                  </dd>
                </div>
              ))}
            </dl>
          )}
        </div>
      </section>
    </div>
  )
}
