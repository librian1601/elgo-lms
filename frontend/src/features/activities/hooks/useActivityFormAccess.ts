import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { courseUnavailable } from '../../courses/hooks/useCourseFormAccess.ts'
import type { CourseFormAccess } from '../../courses/hooks/useCourseFormAccess.ts'
import { useCategoriesQuery, useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { useCanManageActivities } from './useActivityPermissions.ts'

/**
 * The course behind an activity form page, once the user is known to manage
 * its activities. Category roles count only after the category tree is read,
 * so a refusal waits for it rather than flash at a category teacher.
 */
export function useActivityManagedCourse(courseId: string): CourseFormAccess {
  const { t } = useI18n()
  const courseQuery = useCourseQuery(courseId)
  const categoriesQuery = useCategoriesQuery(useHasCapability('category:manage'))
  const course = courseQuery.data
  const canManage = useCanManageActivities(courseId, course?.category_id)

  if (course === undefined) {
    return {
      unavailable: courseUnavailable(
        t,
        courseQuery.isError ? courseQuery.error : undefined,
        () => void courseQuery.refetch(),
      ),
    }
  }
  if (!canManage) {
    return categoriesQuery.isPending
      ? { unavailable: { loadingLabel: t('course.loading') } }
      : {
          unavailable: {
            message: { title: t('formPage.forbiddenTitle'), body: t('activity.create.forbidden') },
          },
        }
  }
  return { course }
}
