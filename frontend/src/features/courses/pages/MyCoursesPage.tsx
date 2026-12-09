import { BookOpen, Compass, Plus, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import {
  Button,
  Input,
  StatusIndicator,
  buttonClassName,
  cn,
} from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { CreateCourseDialog } from '../components/CreateCourseDialog.tsx'
import { ErrorNotice } from '../components/Feedback.tsx'
import { Pagination } from '../components/Pagination.tsx'
import { useCategoryNames } from '../hooks/useCategoryNames.ts'
import { useCanCreateCourse } from '../hooks/useCoursePermissions.ts'
import { useCategoriesQuery, useMyCoursesQuery } from '../hooks/useCourseQueries.ts'
import { usePageParam } from '../hooks/useUrlState.ts'
import type { Course, CourseStatus } from '../types.ts'
import { toFormError } from '../utils/format.ts'

const PAGE_SIZE = 24
const EMPTY_COURSES: readonly Course[] = Object.freeze([])

const STATUS_TONES: Readonly<Record<CourseStatus, StatusTone>> = {
  draft: 'neutral',
  published: 'success',
  archived: 'warning',
}

export function MyCoursesPage() {
  const { t, formatNumber } = useI18n()
  const canCreate = useCanCreateCourse()
  const canManageCategories = useHasCapability('category:manage')
  const [page, setPage] = usePageParam()
  const [searchQuery, setSearchQuery] = useState('')
  const [creating, setCreating] = useState(false)

  const coursesQuery = useMyCoursesQuery({
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
  })
  const categoriesQuery = useCategoriesQuery(canManageCategories)
  const categoryNames = useCategoryNames(categoriesQuery.data?.items)

  const courses = coursesQuery.data?.items ?? EMPTY_COURSES
  const total = coursesQuery.data?.total ?? 0
  const normalizedSearch = searchQuery.trim().toLowerCase()

  const filteredCourses = useMemo(() => {
    if (normalizedSearch.length === 0) {
      return courses
    }
    return courses.filter((course) => {
      const category = categoryNames.get(course.category_id)?.toLowerCase() ?? ''
      return (
        course.title.toLowerCase().includes(normalizedSearch) ||
        course.code.toLowerCase().includes(normalizedSearch) ||
        course.short_name.toLowerCase().includes(normalizedSearch) ||
        category.includes(normalizedSearch)
      )
    })
  }, [categoryNames, courses, normalizedSearch])

  const statusLabel = (status: CourseStatus): string => {
    if (status === 'published') {
      return t('myCourses.statusPublished')
    }
    if (status === 'archived') {
      return t('myCourses.statusArchived')
    }
    return t('myCourses.statusDraft')
  }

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
            <Button variant="primary" onClick={() => setCreating(true)}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              <span>{t('myCourses.createCourse')}</span>
            </Button>
          )}
        </div>
      </header>

      {/* Quick search toolbar */}
      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
        <div className="relative w-full sm:max-w-sm">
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

        <div className="flex items-center gap-2 text-xs text-text-muted">
          {searchQuery.length > 0 && (
            <Button variant="ghost" size="sm" onClick={() => setSearchQuery('')}>
              {t('common.clearSearch')}
            </Button>
          )}
          {coursesQuery.isFetching && !coursesQuery.isPending && (
            <span aria-live="polite">{t('common.updating')}</span>
          )}
        </div>
      </div>

      {coursesQuery.isPending ? (
        <p aria-live="polite" className="py-6 text-sm text-text-muted">
          {t('myCourses.loading')}
        </p>
      ) : coursesQuery.isError ? (
        <ErrorNotice
          message={toFormError(coursesQuery.error).message}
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
              <Button variant="secondary" onClick={() => setCreating(true)}>
                <Plus className="h-4 w-4" aria-hidden="true" />
                <span>{t('myCourses.createCourse')}</span>
              </Button>
            )}
          </div>
        </div>
      ) : filteredCourses.length === 0 ? (
        <div className="rounded-md border border-border bg-surface px-6 py-8 text-center shadow-card">
          <p className="text-sm text-text-muted">
            {t('myCourses.noMatch', { query: searchQuery.trim() })}
          </p>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => setSearchQuery('')}
            className="mt-3"
          >
            {t('common.clearSearch')}
          </Button>
        </div>
      ) : (
        <>
          <ul className="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {filteredCourses.map((course) => {
              const category = categoryNames.get(course.category_id)
              return (
                <li
                  key={course.id}
                  className={cn(
                    'group relative flex flex-col justify-between rounded-md border border-border bg-surface p-5 shadow-card',
                    'transition-[box-shadow,border-color] duration-150 motion-reduce:transition-none hover:border-primary/40 hover:shadow-card-hover',
                  )}
                >
                  <div className="space-y-3">
                    <div className="flex items-center justify-between gap-2">
                      <span
                        translate="no"
                        className="font-mono text-xs font-medium tabular-nums text-primary"
                      >
                        {course.code}
                      </span>
                      <StatusIndicator
                        label={statusLabel(course.status)}
                        tone={STATUS_TONES[course.status]}
                        variant="quiet"
                      />
                    </div>

                    <h2 className="font-display text-lg leading-snug font-medium text-foreground">
                      <Link
                        to={`/courses/${course.id}`}
                        className="rounded-sm after:absolute after:inset-0 group-hover:text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                      >
                        {course.title}
                      </Link>
                    </h2>

                    {course.summary !== '' && (
                      <p className="line-clamp-2 text-sm leading-relaxed text-text-muted">
                        {course.summary}
                      </p>
                    )}
                  </div>

                  <div className="mt-5 flex flex-wrap items-center justify-between gap-2 border-t border-border pt-3 text-xs text-text-muted">
                    <span className="truncate">{category ?? '\u00A0'}</span>
                    {course.self_enrol_enabled && course.status === 'published' && (
                      <span className="shrink-0 font-medium text-accent-foreground">
                        {t('myCourses.selfEnrolOpen')}
                      </span>
                    )}
                  </div>
                </li>
              )
            })}
          </ul>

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

      {creating && <CreateCourseDialog onClose={() => setCreating(false)} />}
    </div>
  )
}
