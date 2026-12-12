import { courseRoute } from '../../courses/utils/routes.ts'

/** Paths of the gradebook screens, with every id encoded. */

/** The course tab that holds the gradebook. */
export const GRADES_TAB = 'grades'

export function gradebookRoute(courseId: string): string {
  return courseRoute(courseId, GRADES_TAB)
}

export function gradebookSettingsRoute(courseId: string): string {
  return `${courseRoute(courseId)}/gradebook/settings`
}

/** One student's grade for one grade item. */
export function gradebookEntryRoute(courseId: string, itemId: string, studentId: string): string {
  return `${courseRoute(courseId)}/gradebook/entries/${encodeURIComponent(itemId)}/${encodeURIComponent(studentId)}`
}
