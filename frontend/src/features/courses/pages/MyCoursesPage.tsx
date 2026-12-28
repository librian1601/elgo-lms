import { BookOpen, Compass, Plus, Search, Upload } from 'lucide-react'
import { lazy, Suspense, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, Input, buttonClassName, cn } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { CourseCardGrid } from '../components/CourseCardGrid.tsx'
import { ErrorNotice } from '../components/Feedback.tsx'
import { Pagination } from '../components/Pagination.tsx'
import { useCategoryNames } from '../hooks/useCategoryNames.ts'
import { useCanCreateCourse, useCreatableCategories } from '../hooks/useCoursePermissions.ts'
import { useCategoriesQuery, useMyCoursesQuery } from '../hooks/useCourseQueries.ts'
import { usePageParam } from '../hooks/useUrlState.ts'
import type { Course, CourseStatus } from '../types.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import { toFormError } from '../utils/format.ts'
import { COURSE_CREATE_ROUTE } from '../utils/routes.ts'

const PAGE_SIZE = 24
const EMPTY_COURSES: readonly Course[] = Object.freeze([])

const RestoreCourseDialog = lazy(async () => {
  const module = await import('../components/RestoreCourseDialog.tsx')
  return { default: module.RestoreCourseDialog }
})

type StatusFilter = 'all' | CourseStatus

const STATUS_FILTER_OPTIONS: readonly {
  readonly value: StatusFilter
  readonly labelKey: TranslationKey
}[] = [
  { value: 'all', labelKey: 'myCourses.filterAll' },
  { value: 'published', labelKey: 'myCourses.filterPublished' },
  { value: 'draft', labelKey: 'myCourses.filterDraft' },
  { value: 'archived', labelKey: 'myCourses.filterArchived' },
]

export function MyCoursesPage() {
  const { t, locale, formatNumber } = useI18n()
  const canCreate = useCanCreateCourse()
  const canManageCategories = useHasCapability('category:manage')
  const [page, setPage] = usePageParam()
  const [searchQuery, setSearchQuery] = useState('')
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all')
  const [restoreOpen, setRestoreOpen] = useState(false)
  const returnTo = useReturnToState()

  const coursesQuery = useMyCoursesQuery({
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
  })
  const categoriesQuery = useCategoriesQuery(canManageCategories)
  const categoryNames = useCategoryNames(categoriesQuery.data?.items)
  const categories = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )
  const creatableCategories = useCreatableCategories(categories)

  const courses = coursesQuery.data?.items ?? EMPTY_COURSES
  const total = coursesQuery.data?.total ?? 0
  const normalizedSearch = searchQuery.trim().toLowerCase()

  const showStatusFilters =
    canCreate || courses.some((course) => course.status !== 'published')

  const filteredCourses = useMemo(() => {
    return courses.filter((course) => {
      if (statusFilter !== 'all' && course.status !== statusFilter) {
        return false
      }
      if (normalizedSearch.length === 0) {
        return true
      }
      const category = categoryNames.get(course.category_id)?.toLowerCase() ?? ''
      return (
        course.title.toLowerCase().includes(normalizedSearch) ||
        course.code.toLowerCase().includes(normalizedSearch) ||
        course.short_name.toLowerCase().includes(normalizedSearch) ||
        category.includes(normalizedSearch)
      )
    })
  }, [categoryNames, courses, normalizedSearch, statusFilter])

  const hasActiveFilter = searchQuery.length > 0 || statusFilter !== 'all'

  return (
    <div className="space-y-7">
      <header className="flex flex-col justify-between gap-4 border-b border-border pb-6 sm:flex-row sm:items-end">
        <div className="space-y-1.5">
          <div className="flex flex-wrap items-baseline gap-3">
            <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
              {t('myCourses.title')}
            </h1>
            {coursesQuery.data !== undefined && (
              <span className="text-xs tabular-nums text-text-muted">
                {t(total === 1 ? 'myCourses.countOne' : 'myCourses.countMany', {
                  count: formatNumber(total),
                })}
              </span>
            )}
          </div>
          <p className="text-sm text-text-muted">{t('myCourses.subtitle')}</p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <Link to="/courses" className={buttonClassName('secondary')}>
            <Compass className="h-4 w-4" aria-hidden="true" />
            <span>{t('myCourses.browseCatalog')}</span>
          </Link>

          {canCreate && (
            <>
              <Button variant="secondary" onClick={() => setRestoreOpen(true)}>
                <Upload className="h-4 w-4" aria-hidden="true" />
                <span>{t('course.transfer.restoreAction')}</span>
              </Button>
              <Link
                to={COURSE_CREATE_ROUTE}
                state={returnTo}
                className={buttonClassName('primary')}
              >
                <Plus className="h-4 w-4" aria-hidden="true" />
                <span>{t('myCourses.createCourse')}</span>
              </Link>
            </>
          )}
        </div>
      </header>

      {/* Search + Status Filter Chips Toolbar */}
      <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
        <div className="relative w-full lg:max-w-sm">
          <Search
            className="pointer-events-none absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted"
            aria-hidden="true"
          />
          <Input
            type="search"
            name="my-courses-search"
            aria-label={t('myCourses.searchLabel')}
            value={searchQuery}
            onChange={(event) => setSearchQuery(event.target.value)}
            placeholder={t('myCourses.searchPlaceholder')}
            spellCheck={false}
            className="ps-9"
          />
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {showStatusFilters && (
            <div
              role="group"
              aria-label={t('myCourses.filterStatusAria')}
              className="flex flex-wrap items-center gap-1.5"
            >
              {STATUS_FILTER_OPTIONS.map((option) => {
                const active = statusFilter === option.value
                return (
                  <button
                    key={option.value}
                    type="button"
                    aria-pressed={active}
                    onClick={() => setStatusFilter(option.value)}
                    className={cn(
                      'inline-flex h-8 cursor-pointer items-center rounded-sm border px-3 text-xs font-medium transition-colors',
                      'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                      active
                        ? 'border-primary bg-primary text-primary-foreground'
                        : 'border-border bg-surface text-text-muted hover:bg-surface-muted hover:text-foreground',
                    )}
                  >
                    {t(option.labelKey)}
                  </button>
                )
              })}
            </div>
          )}

          {hasActiveFilter && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setSearchQuery('')
                setStatusFilter('all')
              }}
            >
              {t('catalog.clearFilters')}
            </Button>
          )}

          {coursesQuery.isFetching && !coursesQuery.isPending && (
            <span aria-live="polite" className="text-xs text-text-muted">
              {t('common.updating')}
            </span>
          )}
        </div>
      </div>

      {coursesQuery.isPending ? (
        <p aria-live="polite" className="py-6 text-sm text-text-muted">
          {t('myCourses.loading')}
        </p>
      ) : coursesQuery.isError ? (
        <ErrorNotice
          message={toFormError(coursesQuery.error, {}, {}, locale).message}
          onRetry={() => {
            void coursesQuery.refetch()
          }}
        />
      ) : courses.length === 0 && page === 1 ? (
        <div className="rounded-md border border-border bg-surface p-8 text-center shadow-card">
          <div className="mx-auto flex h-11 w-11 items-center justify-center rounded-sm bg-accent-soft text-accent-foreground">
            <BookOpen className="h-5 w-5" aria-hidden="true" />
          </div>
          <h2 className="mt-4 font-display text-xl font-medium text-foreground">
            {t('myCourses.emptyTitle')}
          </h2>
          <p className="mx-auto mt-1.5 max-w-md text-sm text-text-muted">
            {t('myCourses.emptyBody')}
          </p>
          <div className="mt-5 flex flex-wrap items-center justify-center gap-2.5">
            <Link to="/courses" className={buttonClassName('primary')}>
              <Compass className="h-4 w-4" aria-hidden="true" />
              <span>{t('myCourses.browseCatalog')}</span>
            </Link>
            {canCreate && (
              <Link
                to={COURSE_CREATE_ROUTE}
                state={returnTo}
                className={buttonClassName('secondary')}
              >
                <Plus className="h-4 w-4" aria-hidden="true" />
                <span>{t('myCourses.createCourse')}</span>
              </Link>
            )}
          </div>
        </div>
      ) : filteredCourses.length === 0 ? (
        <div className="rounded-md border border-border bg-surface px-6 py-8 text-center shadow-card">
          <p className="text-sm text-text-muted">
            {searchQuery.trim().length > 0
              ? t('myCourses.noMatch', { query: searchQuery.trim() })
              : t('catalog.emptyFiltered')}
          </p>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setSearchQuery('')
              setStatusFilter('all')
            }}
            className="mt-3"
          >
            {t('catalog.clearFilters')}
          </Button>
        </div>
      ) : (
        <>
          <CourseCardGrid courses={filteredCourses} categoryNames={categoryNames} showStatus />

          {total > PAGE_SIZE && (
            <Pagination
              page={page}
              pageSize={PAGE_SIZE}
              total={total}
              busy={coursesQuery.isFetching}
              onPageChange={setPage}
            />
          )}
        </>
      )}

      {restoreOpen && canCreate && (
        <Suspense fallback={null}>
          <RestoreCourseDialog
            categories={creatableCategories}
            onClose={() => setRestoreOpen(false)}
          />
        </Suspense>
      )}
    </div>
  )
}
