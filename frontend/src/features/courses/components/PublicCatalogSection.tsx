import { Link } from 'react-router'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useCategoryNames } from '../hooks/useCategoryNames.ts'
import { useCategoriesQuery, useCoursesQuery } from '../hooks/useCourseQueries.ts'
import { toFormError } from '../utils/format.ts'
import { CourseRegister } from './CourseRegister.tsx'
import { ErrorNotice } from './Feedback.tsx'

const PREVIEW_PARAMS = { status: 'published', limit: 6, offset: 0 } as const

/** The newest published courses, always as a visitor would see them. */
export function PublicCatalogSection() {
  const coursesQuery = useCoursesQuery(PREVIEW_PARAMS, true)
  const categoriesQuery = useCategoriesQuery()
  const categoryNames = useCategoryNames(categoriesQuery.data?.items)

  return (
    <section aria-labelledby="public-catalog-heading" className="border-t border-border">
      <div className="mx-auto max-w-6xl space-y-6 px-5 py-14 sm:px-8 sm:py-16">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div className="max-w-xl space-y-2">
            <h2
              id="public-catalog-heading"
              className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl"
            >
              Katalog kelas publik
            </h2>
            <p className="text-sm text-text-muted sm:text-base">
              Kelas terbaru yang terbuka untuk dilihat tanpa masuk.
            </p>
          </div>
          <Link to="/courses" className={buttonClassName('secondary')}>
            Lihat semua kelas
          </Link>
        </div>

        {coursesQuery.isPending ? (
          <p aria-live="polite" className="text-sm text-text-muted">
            Memuat katalog…
          </p>
        ) : coursesQuery.isError ? (
          <ErrorNotice
            message={toFormError(coursesQuery.error).message}
            onRetry={() => void coursesQuery.refetch()}
          />
        ) : coursesQuery.data.items.length === 0 ? (
          <p className="border-y border-border py-6 text-sm text-text-muted">
            Belum ada kelas publik yang diterbitkan.
          </p>
        ) : (
          <CourseRegister
            courses={coursesQuery.data.items}
            categoryNames={categoryNames}
            headingLevel="h3"
          />
        )}
      </div>
    </section>
  )
}
