import { Plus, Search, Upload } from 'lucide-react'
import { lazy, Suspense, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, Input, Select, buttonClassName } from '../../../components/ui/index.ts'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { CourseCardGrid } from '../components/CourseCardGrid.tsx'
import { ErrorNotice } from '../components/Feedback.tsx'
import { Pagination } from '../components/Pagination.tsx'
import { useCategoryNames } from '../hooks/useCategoryNames.ts'
import { useCanCreateCourse, useCreatableCategories } from '../hooks/useCoursePermissions.ts'
import { useCategoriesQuery, useCoursesQuery } from '../hooks/useCourseQueries.ts'
import { usePageParam, useSearchParamInput, useUpdateParams } from '../hooks/useUrlState.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import { isCourseStatus, toFormError } from '../utils/format.ts'
import { COURSE_CREATE_ROUTE } from '../utils/routes.ts'

const PAGE_SIZE = 18

const RestoreCourseDialog = lazy(async () => {
  const module = await import('../components/RestoreCourseDialog.tsx')
  return { default: module.RestoreCourseDialog }
})

export function CourseCatalogPage() {
  const { t, locale, formatNumber } = useI18n()
  const isSignedIn = useAuthStore((state) => state.status === 'authenticated')
  const canCreate = useCanCreateCourse()
  const [restoreOpen, setRestoreOpen] = useState(false)
  const [params] = useSearchParams()
  const updateParams = useUpdateParams()
  const [page, setPage] = usePageParam()
  const search = useSearchParamInput('q')
  const returnTo = useReturnToState()

  const categoryId = params.get('category') ?? ''
  const statusParam = params.get('status')
  const status = isSignedIn && isCourseStatus(statusParam) ? statusParam : undefined
  const hasFilters = search.committed !== '' || categoryId !== '' || status !== undefined

  const categoriesQuery = useCategoriesQuery(useHasCapability('category:manage'))
  const categoryNames = useCategoryNames(categoriesQuery.data?.items)
  const categories = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )
  const creatableCategories = useCreatableCategories(categories)

  const statusOptions = useMemo(
    () => [
      { value: 'published', label: t('myCourses.filterPublished') },
      { value: 'draft', label: t('myCourses.filterDraft') },
      { value: 'archived', label: t('myCourses.filterArchived') },
    ],
    [t],
  )

  const coursesQuery = useCoursesQuery({
    categoryId: categoryId || undefined,
    status,
    search: search.committed.slice(0, 100) || undefined,
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
  })
  const courses = coursesQuery.data?.items ?? []

  const clearFilters = () => {
    search.clear()
    updateParams({ q: null, category: null, status: null, page: null })
  }

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
        <div className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {t('catalog.pageTitle')}
          </h1>
          <p className="text-sm text-text-muted">
            {isSignedIn ? t('catalog.pageSubtitleAuth') : t('catalog.pageSubtitleGuest')}
          </p>
        </div>
        {canCreate && (
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="secondary" onClick={() => setRestoreOpen(true)}>
              <Upload className="h-4 w-4" aria-hidden="true" />
              <span>{t('course.transfer.restoreAction')}</span>
            </Button>
            <Link to={COURSE_CREATE_ROUTE} state={returnTo} className={buttonClassName('primary')}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              <span>{t('myCourses.createCourse')}</span>
            </Link>
          </div>
        )}
      </header>

      <form
        role="search"
        onSubmit={(event) => event.preventDefault()}
        className="flex flex-col gap-3 rounded-md border border-border bg-surface p-4 shadow-card sm:flex-row sm:flex-wrap sm:items-end"
      >
        <div className="relative min-w-0 flex-1 sm:min-w-56">
          <Search
            className="pointer-events-none absolute start-3 bottom-2.5 h-4 w-4 text-text-muted"
            aria-hidden="true"
          />
          <Input
            label={t('catalog.searchLabel')}
            type="search"
            name="q"
            value={search.input}
            onChange={(event) => search.onChange(event.target.value)}
            placeholder={t('catalog.searchPlaceholder')}
            maxLength={100}
            autoComplete="off"
            spellCheck={false}
            className="ps-9"
          />
        </div>
        <div className="sm:w-56">
          <Select
            label={t('catalog.categoryLabel')}
            name="category"
            value={categoryId}
            onChange={(event) => updateParams({ category: event.target.value, page: null })}
            placeholder={t('catalog.allCategories')}
            options={categories.map((node) => ({ value: node.category.id, label: node.path }))}
          />
        </div>
        {isSignedIn && (
          <div className="sm:w-44">
            <Select
              label={t('catalog.statusLabel')}
              name="status"
              value={status ?? ''}
              onChange={(event) => updateParams({ status: event.target.value, page: null })}
              placeholder={t('catalog.allStatuses')}
              options={statusOptions}
            />
          </div>
        )}
        {hasFilters && (
          <Button variant="ghost" onClick={clearFilters}>
            {t('catalog.clearFilters')}
          </Button>
        )}
      </form>

      {categoriesQuery.isError && (
        <ErrorNotice
          message={t('catalog.categoriesLoadError')}
          onRetry={() => void categoriesQuery.refetch()}
        />
      )}

      <p aria-live="polite" className="text-xs text-text-muted tabular-nums">
        {coursesQuery.isFetching
          ? t('catalog.loadingCount')
          : coursesQuery.data !== undefined
            ? t(coursesQuery.data.total === 1 ? 'myCourses.countOne' : 'myCourses.countMany', {
                count: formatNumber(coursesQuery.data.total),
              })
            : ''}
      </p>

      {coursesQuery.isError ? (
        <ErrorNotice
          message={toFormError(coursesQuery.error, {}, {}, locale).message}
          onRetry={() => void coursesQuery.refetch()}
        />
      ) : coursesQuery.data === undefined ? null : courses.length === 0 ? (
        <div className="space-y-3 rounded-md border border-border bg-surface px-6 py-8 shadow-card">
          <p className="text-sm text-text-muted">
            {page > 1
              ? t('catalog.emptyPage')
              : hasFilters
                ? t('catalog.emptyFiltered')
                : t('catalog.emptyAll')}
          </p>
          {page > 1 ? (
            <Button size="sm" onClick={() => setPage(1)}>
              {t('catalog.firstPage')}
            </Button>
          ) : hasFilters ? (
            <Button size="sm" onClick={clearFilters}>
              {t('catalog.clearFilters')}
            </Button>
          ) : null}
        </div>
      ) : (
        <>
          <CourseCardGrid
            courses={courses}
            categoryNames={categoryNames}
            showStatus={isSignedIn}
          />
          <Pagination
            page={page}
            pageSize={PAGE_SIZE}
            total={coursesQuery.data.total}
            busy={coursesQuery.isFetching}
            onPageChange={setPage}
          />
        </>
      )}

      {restoreOpen && canCreate && (
        <Suspense fallback={null}>
          <RestoreCourseDialog
            categories={creatableCategories}
            defaultCategoryId={categoryId || undefined}
            onClose={() => setRestoreOpen(false)}
          />
        </Suspense>
      )}
    </div>
  )
}
