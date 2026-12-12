import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { courseUnavailable } from '../../courses/hooks/useCourseFormAccess.ts'
import type { CourseFormAccess } from '../../courses/hooks/useCourseFormAccess.ts'
import { useCategoriesQuery, useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { useTeachingCapability } from './useActivityPermissions.ts'
import type { TeachingCapability } from './useActivityPermissions.ts'

/**
 * The course behind a teaching form page, once the user is known to hold the
 * capability it needs. Category roles count only after the category tree is
 * read, so a refusal waits for it rather than flash at a category teacher.
 * `forbiddenBody` explains a refusal.
 */
export function useTeachingCourse(
  courseId: string,
  capability: TeachingCapability,
  forbiddenBody: string,
): CourseFormAccess {
  const { t } = useI18n()
  const courseQuery = useCourseQuery(courseId)
  const categoriesQuery = useCategoriesQuery(useHasCapability('category:manage'))
  const course = courseQuery.data
  const allowed = useTeachingCapability(capability, courseId, course?.category_id)

  if (course === undefined) {
    return {
      unavailable: courseUnavailable(
        t,
        courseQuery.isError ? courseQuery.error : undefined,
        () => void courseQuery.refetch(),
      ),
    }
  }
  if (!allowed) {
    return categoriesQuery.isPending
      ? { unavailable: { loadingLabel: t('course.loading') } }
      : { unavailable: { message: { title: t('formPage.forbiddenTitle'), body: forbiddenBody } } }
  }
  return { course }
}

/** The course behind an activity form page, once the user manages its activities. */
export function useActivityManagedCourse(courseId: string): CourseFormAccess {
  const { t } = useI18n()
  return useTeachingCourse(courseId, 'activity:manage', t('activity.create.forbidden'))
}
