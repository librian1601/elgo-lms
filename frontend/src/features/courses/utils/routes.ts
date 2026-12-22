import type { BreadcrumbItem } from '../../../components/layout/breadcrumbItem.ts'
import type { Course } from '../types.ts'

/** Paths of the course screens, with every id encoded. */

export const COURSE_CREATE_ROUTE = '/courses/new'

export function courseRoute(courseId: string, tab?: string): string {
  const path = `/courses/${encodeURIComponent(courseId)}`
  return tab === undefined ? path : `${path}?tab=${encodeURIComponent(tab)}`
}

export function courseSettingsRoute(courseId: string): string {
  return `${courseRoute(courseId)}/settings`
}

export function newSectionRoute(courseId: string): string {
  return `${courseRoute(courseId)}/sections/new`
}

export function editSectionRoute(courseId: string, sectionId: string): string {
  return `${courseRoute(courseId)}/sections/${encodeURIComponent(sectionId)}/edit`
}

export function newParticipantRoute(courseId: string): string {
  return `${courseRoute(courseId)}/participants/new`
}

export function editParticipantRoute(courseId: string, userId: string): string {
  return `${courseRoute(courseId)}/participants/${encodeURIComponent(userId)}/edit`
}

/** Categories are managed in Site Administration. */
export const CATEGORIES_ROUTE = '/admin/categories'
export const NEW_CATEGORY_ROUTE = `${CATEGORIES_ROUTE}/new`

export function editCategoryRoute(categoryId: string): string {
  return `${CATEGORIES_ROUTE}/${encodeURIComponent(categoryId)}/edit`
}

/** The breadcrumb that leads back to a course. */
export function courseCrumb(course: Pick<Course, 'id' | 'title'>): BreadcrumbItem {
  return { label: course.title, to: courseRoute(course.id) }
}
