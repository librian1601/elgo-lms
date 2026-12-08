import { Plus } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import { Button, Input, Select } from '../../../components/ui/index.ts'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { CourseRegister } from '../components/CourseRegister.tsx'
import { CreateCourseDialog } from '../components/CreateCourseDialog.tsx'
import { ErrorNotice } from '../components/Feedback.tsx'
import { Pagination } from '../components/Pagination.tsx'
import { useCategoryNames } from '../hooks/useCategoryNames.ts'
import { useCategoriesQuery, useCoursesQuery } from '../hooks/useCourseQueries.ts'
import { useCanCreateCourse } from '../hooks/useCoursePermissions.ts'
import { usePageParam, useSearchParamInput, useUpdateParams } from '../hooks/useUrlState.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import { COURSE_STATUS, isCourseStatus, toFormError } from '../utils/format.ts'

const PAGE_SIZE = 20

const STATUS_OPTIONS = Object.entries(COURSE_STATUS).map(([value, { label }]) => ({
  value,
  label,
}))

export function CourseCatalogPage() {
  const isSignedIn = useAuthStore((state) => state.status === 'authenticated')
  const canCreate = useCanCreateCourse()
  const [params] = useSearchParams()
  const updateParams = useUpdateParams()
  const [page, setPage] = usePageParam()
  const search = useSearchParamInput('q')
  const [creating, setCreating] = useState(false)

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
            Katalog kelas
          </h1>
          <p className="text-sm text-text-muted">
            {isSignedIn
              ? 'Kelas publik beserta kelas yang dapat Anda akses.'
              : 'Kelas publik yang sedang diterbitkan.'}
          </p>
        </div>
        {canCreate && (
          <Button variant="primary" onClick={() => setCreating(true)}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>Buat Kelas Baru</span>
          </Button>
        )}
      </header>

      <form
        role="search"
        onSubmit={(event) => event.preventDefault()}
        className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end"
      >
        <div className="min-w-0 flex-1 sm:min-w-56">
          <Input
            label="Cari kelas"
            type="search"
            name="q"
            value={search.input}
            onChange={(event) => search.onChange(event.target.value)}
            placeholder="Judul atau kode kelas…"
            maxLength={100}
            autoComplete="off"
            spellCheck={false}
          />
        </div>
        <div className="sm:w-56">
          <Select
            label="Kategori"
            name="category"
            value={categoryId}
            onChange={(event) => updateParams({ category: event.target.value, page: null })}
            placeholder="Semua kategori"
            options={categories.map((node) => ({ value: node.category.id, label: node.path }))}
          />
        </div>
        {isSignedIn && (
          <div className="sm:w-40">
            <Select
              label="Status"
              name="status"
              value={status ?? ''}
              onChange={(event) => updateParams({ status: event.target.value, page: null })}
              placeholder="Semua status"
              options={STATUS_OPTIONS}
            />
          </div>
        )}
        {hasFilters && (
          <Button variant="ghost" onClick={clearFilters}>
            Hapus filter
          </Button>
        )}
      </form>

      {categoriesQuery.isError && (
        <ErrorNotice
          message="Daftar kategori gagal dimuat."
          onRetry={() => void categoriesQuery.refetch()}
        />
      )}

      <p aria-live="polite" className="text-xs text-text-muted tabular-nums">
        {coursesQuery.isFetching
          ? 'Memuat…'
          : coursesQuery.data !== undefined
            ? `${coursesQuery.data.total} kelas`
            : ''}
      </p>

      {coursesQuery.isError ? (
        <ErrorNotice
          message={toFormError(coursesQuery.error).message}
          onRetry={() => void coursesQuery.refetch()}
        />
      ) : coursesQuery.data === undefined ? null : courses.length === 0 ? (
        <div className="space-y-3 border-y border-border py-8">
          <p className="text-sm text-text-muted">
            {page > 1
              ? 'Halaman ini kosong.'
              : hasFilters
                ? 'Tidak ada kelas yang cocok dengan filter.'
                : 'Belum ada kelas di katalog.'}
          </p>
          {page > 1 ? (
            <Button size="sm" onClick={() => setPage(1)}>
              Ke halaman pertama
            </Button>
          ) : hasFilters ? (
            <Button size="sm" onClick={clearFilters}>
              Hapus filter
            </Button>
          ) : null}
        </div>
      ) : (
        <>
          <CourseRegister courses={courses} categoryNames={categoryNames} showStatus={isSignedIn} />
          <Pagination
            page={page}
            pageSize={PAGE_SIZE}
            total={coursesQuery.data.total}
            busy={coursesQuery.isFetching}
            onPageChange={setPage}
          />
        </>
      )}

      {creating && <CreateCourseDialog onClose={() => setCreating(false)} />}
    </div>
  )
}
