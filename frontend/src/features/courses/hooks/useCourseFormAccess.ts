import { useI18n } from '../../../core/i18n/index.ts'
import type { I18nContextValue } from '../../../core/i18n/index.ts'
import type { FormPageMessage } from '../components/FormPageUnavailable.tsx'
import type { CourseDetail } from '../types.ts'
import { useCourseQuery } from './useCourseQueries.ts'
import { PARTICIPANTS_PAGE_SIZE, useEnrollmentsQuery } from './useEnrollmentQueries.ts'

/** The same page the workspace reads, so both share one cached answer. */
const FIRST_PARTICIPANTS_PAGE = { limit: PARTICIPANTS_PAGE_SIZE, offset: 0 }

/** Why a course form page cannot show its form yet, in the props of FormPageUnavailable. */
export interface CourseFormUnavailable {
  readonly error?: unknown
  readonly onRetry?: () => void
  readonly loadingLabel?: string
  readonly forbidden?: FormPageMessage
  readonly notFound?: FormPageMessage
  readonly message?: FormPageMessage
}

export type CourseFormAccess =
  | { readonly course: CourseDetail; readonly unavailable?: undefined }
  | { readonly course?: undefined; readonly unavailable: CourseFormUnavailable }

/** The course could not be read, or is still loading. */
export function courseUnavailable(
  t: I18nContextValue['t'],
  error: unknown,
  onRetry: () => void,
): CourseFormUnavailable {
  return {
    error,
    onRetry,
    loadingLabel: t('course.loading'),
    forbidden: { title: t('course.forbiddenTitle'), body: t('course.unavailableAuth') },
    notFound: { title: t('course.notFoundTitle'), body: t('formPage.notFoundBody') },
  }
}

/**
 * The course behind a form page, once the server has shown that the user may
 * manage it: as in the workspace, the participant list answers only them.
 */
export function useManagedCourse(courseId: string): CourseFormAccess {
  const { t } = useI18n()
  const courseQuery = useCourseQuery(courseId)
  const access = useEnrollmentsQuery(courseId, FIRST_PARTICIPANTS_PAGE)
  const course = courseQuery.data

  if (course === undefined) {
    return {
      unavailable: courseUnavailable(
        t,
        courseQuery.isError ? courseQuery.error : undefined,
        () => void courseQuery.refetch(),
      ),
    }
  }
  // Answered once is enough: a later refetch that fails must not take an open
  // form, and what was typed into it, off the screen.
  if (access.data === undefined) {
    return {
      unavailable: access.isError
        ? {
            error: access.error,
            onRetry: () => void access.refetch(),
            forbidden: {
              title: t('formPage.forbiddenTitle'),
              body: t('course.manage.forbiddenBody'),
            },
          }
        : { loadingLabel: t('course.loading') },
    }
  }
  return { course }
}
