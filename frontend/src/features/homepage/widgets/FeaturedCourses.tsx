import { ArrowRight } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { Select, buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { CourseCardGrid } from '../../courses/components/CourseCardGrid.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useCategoryNames } from '../../courses/hooks/useCategoryNames.ts'
import { useCategoriesQuery, useCoursesQuery } from '../../courses/hooks/useCourseQueries.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { WidgetHeader } from '../components/WidgetHeader.tsx'
import type { WidgetProps } from '../types.ts'

/** The newest public courses, always as a visitor would see them. */
export function FeaturedCourses({ props }: { readonly props: WidgetProps<'featured_courses'> }) {
  const { t, locale } = useI18n()
  const [categoryId, setCategoryId] = useState('')
  const categoriesQuery = useCategoriesQuery()
  const categoryNames = useCategoryNames(categoriesQuery.data?.items)
  const coursesQuery = useCoursesQuery(
    {
      status: 'published',
      limit: props.limit,
      offset: 0,
      categoryId: props.show_category_filter && categoryId !== '' ? categoryId : undefined,
    },
    true,
  )
  const emptyText = categoryId !== '' ? t('catalog.emptyFiltered') : props.empty_text

  return (
    <div className="space-y-6">
      <WidgetHeader
        title={props.title}
        subtitle={props.subtitle}
        actions={
          <div className="flex flex-wrap items-end gap-3">
            {props.show_category_filter && (
              <Select
                label={t('catalog.categoryLabel')}
                value={categoryId}
                placeholder={t('catalog.allCategories')}
                options={(categoriesQuery.data?.items ?? []).map(({ id, name }) => ({
                  value: id,
                  label: name,
                }))}
                onChange={(event) => setCategoryId(event.target.value)}
              />
            )}
            <Link to="/courses" className={buttonClassName('secondary')}>
              <span>{t('catalog.viewAll')}</span>
              <ArrowRight className="h-4 w-4 rtl:rotate-180" aria-hidden="true" />
            </Link>
          </div>
        }
      />
      {coursesQuery.isPending ? (
        <p role="status" className="text-sm text-text-muted">
          {t('catalog.loading')}
        </p>
      ) : coursesQuery.isError ? (
        <ErrorNotice
          message={toFormError(coursesQuery.error, {}, {}, locale).message}
          onRetry={() => void coursesQuery.refetch()}
        />
      ) : coursesQuery.data.items.length === 0 ? (
        <p className="rounded-md border border-border bg-surface px-6 py-8 text-sm text-text-muted shadow-card">
          {emptyText !== '' ? emptyText : t('catalog.emptyPublic')}
        </p>
      ) : (
        <CourseCardGrid
          courses={coursesQuery.data.items}
          categoryNames={categoryNames}
          headingLevel="h3"
          columns="container"
        />
      )}
    </div>
  )
}
