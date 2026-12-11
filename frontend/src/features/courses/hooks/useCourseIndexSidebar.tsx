import { useMemo } from 'react'
import { useContextualSidebar } from '../../../components/layout/contextualSidebarContext.ts'
import type { ContextualSidebarConfig } from '../../../components/layout/contextualSidebarContext.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useCourseActivitiesQuery } from '../../activities/hooks/useActivityQueries.ts'
import { CourseIndexNav } from '../components/CourseIndexNav.tsx'
import type { CourseDetail } from '../types.ts'

export interface UseCourseIndexSidebarOptions {
  readonly course: CourseDetail | undefined
  readonly activeActivityId?: string
}

/**
 * Registers the collapsible Course Index inside AppShell's contextual sidebar
 * whenever the user is inside a Course Workspace or Activity Detail route.
 */
export function useCourseIndexSidebar({
  course,
  activeActivityId,
}: UseCourseIndexSidebarOptions): void {
  const { t } = useI18n()
  const activitiesQuery = useCourseActivitiesQuery(course?.id ?? '')
  const activities = course !== undefined ? activitiesQuery.data?.items : undefined

  const config = useMemo<ContextualSidebarConfig | null>(() => {
    if (course === undefined) {
      return null
    }
    const shortTitle = course.short_name.trim() || course.title
    return {
      id: `course-index-${course.id}`,
      title: shortTitle,
      subtitle: course.code,
      ariaLabel: t('course.indexTitle'),
      render: ({ onNavigate }) => (
        <CourseIndexNav
          courseId={course.id}
          sections={course.sections}
          activities={activities}
          activeActivityId={activeActivityId}
          onNavigate={onNavigate}
        />
      ),
    }
  }, [activeActivityId, activities, course, t])

  useContextualSidebar(config)
}
