import { useEffect } from 'react'
import { Outlet, useLocation } from 'react-router'
import { useCourseQuery } from '../../features/courses/hooks/useCourseQueries.ts'
import { useAuthStore } from '../auth/authStore.ts'
import {
  extractCourseIdFromPathname,
  preloadLocaleDictionary,
  useI18n,
} from '../i18n/index.ts'

/**
 * Syncs `course.force_language` into `I18nProvider` whenever the router is
 * inside any course route (`/courses/:id` or `/courses/:courseId/...`), so
 * both the shell (`TopNavBar`, dialogs) and all course sub-pages switch
 * consistently and revert automatically upon leaving the course.
 */
export function CourseLocaleSync() {
  const location = useLocation()
  const authStatus = useAuthStore((state) => state.status)
  const { setCourseForceLanguage } = useI18n()

  const courseId = extractCourseIdFromPathname(location.pathname)
  const courseQuery = useCourseQuery(
    courseId ?? '',
    courseId !== null && authStatus !== 'booting',
  )

  const rawForceLanguage = courseId !== null ? courseQuery.data?.force_language : undefined
  const forcedLocale =
    rawForceLanguage === 'id' || rawForceLanguage === 'en' ? rawForceLanguage : null

  useEffect(() => {
    if (forcedLocale === null) {
      setCourseForceLanguage(null)
      return
    }
    let cancelled = false
    void preloadLocaleDictionary(forcedLocale)
      .catch(() => undefined)
      .then(() => {
        if (!cancelled) {
          setCourseForceLanguage(forcedLocale)
        }
      })
    return () => {
      cancelled = true
    }
  }, [forcedLocale, setCourseForceLanguage])

  useEffect(() => {
    return () => {
      setCourseForceLanguage(null)
    }
  }, [setCourseForceLanguage])

  return <Outlet />
}
