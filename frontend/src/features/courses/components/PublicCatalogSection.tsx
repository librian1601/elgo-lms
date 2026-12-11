import { ArrowRight } from 'lucide-react'
import { Link } from 'react-router'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useCategoryNames } from '../hooks/useCategoryNames.ts'
import { useCategoriesQuery, useCoursesQuery } from '../hooks/useCourseQueries.ts'
import { toFormError } from '../utils/format.ts'
import { CourseCardGrid } from './CourseCardGrid.tsx'
import { ErrorNotice } from './Feedback.tsx'

const PREVIEW_PARAMS = { status: 'published', limit: 6, offset: 0 } as const

/** The newest published courses, always as a visitor would see them. */
export function PublicCatalogSection() {
  const { t, locale } = useI18n()
  const coursesQuery = useCoursesQuery(PREVIEW_PARAMS, true)
  const categoriesQuery = useCategoriesQuery()
  const categoryNames = useCategoryNames(categoriesQuery.data?.items)

  return (
    <section aria-labelledby="public-catalog-heading" className="border-t border-border">
      <div className="mx-auto max-w-6xl space-y-6 px-5 py-14 sm:px-8 sm:py-16">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div className="max-w-xl space-y-1.5">
            <h2
              id="public-catalog-heading"
              className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl"
            >
              {t('catalog.publicTitle')}
            </h2>
            <p className="text-sm text-text-muted sm:text-base">{t('catalog.publicSubtitle')}</p>
          </div>
          <Link to="/courses" className={buttonClassName('secondary')}>
            <span>{t('catalog.viewAll')}</span>
            <ArrowRight className="h-4 w-4" aria-hidden="true" />
          </Link>
        </div>

        {coursesQuery.isPending ? (
          <p aria-live="polite" className="text-sm text-text-muted">
            {t('catalog.loading')}
          </p>
        ) : coursesQuery.isError ? (
          <ErrorNotice
            message={toFormError(coursesQuery.error, {}, {}, locale).message}
            onRetry={() => void coursesQuery.refetch()}
          />
        ) : coursesQuery.data.items.length === 0 ? (
          <p className="rounded-md border border-border bg-surface px-6 py-8 text-sm text-text-muted shadow-card">
            {t('catalog.emptyPublic')}
          </p>
        ) : (
          <CourseCardGrid
            courses={coursesQuery.data.items}
            categoryNames={categoryNames}
            headingLevel="h3"
          />
        )}
      </div>
    </section>
  )
}
