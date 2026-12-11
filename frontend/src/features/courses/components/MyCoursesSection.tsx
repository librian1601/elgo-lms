import { Plus } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { Button, buttonClassName } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useCategoryNames } from '../hooks/useCategoryNames.ts'
import { useCanCreateCourse } from '../hooks/useCoursePermissions.ts'
import { useCategoriesQuery, useMyCoursesQuery } from '../hooks/useCourseQueries.ts'
import { usePageParam } from '../hooks/useUrlState.ts'
import { toFormError } from '../utils/format.ts'
import { CourseRegister } from './CourseRegister.tsx'
import { CreateCourseDialog } from './CreateCourseDialog.tsx'
import { ErrorNotice } from './Feedback.tsx'
import { Pagination } from './Pagination.tsx'

const PAGE_SIZE = 10

export function MyCoursesSection() {
  const { t } = useI18n()
  const canCreate = useCanCreateCourse()
  const [page, setPage] = usePageParam()
  const [creating, setCreating] = useState(false)
  const coursesQuery = useMyCoursesQuery({ limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE })
  const categoriesQuery = useCategoriesQuery(useHasCapability('category:manage'))
  const categoryNames = useCategoryNames(categoriesQuery.data?.items)
  const courses = coursesQuery.data?.items ?? []

  return (
    <section aria-labelledby="my-courses-heading" className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <h2
          id="my-courses-heading"
          className="font-display text-xl font-medium tracking-tight text-foreground"
        >
          {t('myCourses.title')}
        </h2>
        {canCreate && (
          <Button variant="primary" onClick={() => setCreating(true)}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>{t('myCourses.createCourse')}</span>
          </Button>
        )}
      </div>

      {coursesQuery.isPending ? (
        <p aria-live="polite" className="text-sm text-text-muted">
          {t('myCourses.loading')}
        </p>
      ) : coursesQuery.isError ? (
        <ErrorNotice
          message={toFormError(coursesQuery.error).message}
          onRetry={() => void coursesQuery.refetch()}
        />
      ) : courses.length === 0 && page === 1 ? (
        <div className="space-y-3 border-y border-border py-6">
          <p className="text-sm text-text-muted">{t('myCourses.emptyBody')}</p>
          <Link to="/courses" className={buttonClassName('secondary', 'sm')}>
            {t('myCourses.browseCatalog')}
          </Link>
        </div>
      ) : (
        <>
          <CourseRegister
            courses={courses}
            categoryNames={categoryNames}
            headingLevel="h3"
            showStatus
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

      {creating && <CreateCourseDialog onClose={() => setCreating(false)} />}
    </section>
  )
}
