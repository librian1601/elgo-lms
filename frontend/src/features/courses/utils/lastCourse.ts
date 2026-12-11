import { isRecord } from '../../../api/types.ts'

export const LAST_COURSE_STORAGE_KEY = 'elgo-lms:last-course:v1'

export interface LastVisitedCourse {
  readonly id: string
  readonly code: string
  readonly title: string
  readonly visitedAt: string
}

function isLastVisitedCourse(value: unknown): value is LastVisitedCourse {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['id'] === 'string' &&
    value['id'].length > 0 &&
    typeof value['code'] === 'string' &&
    typeof value['title'] === 'string' &&
    value['title'].length > 0 &&
    typeof value['visitedAt'] === 'string'
  )
}

export function readLastVisitedCourse(): LastVisitedCourse | null {
  if (typeof window === 'undefined') {
    return null
  }
  try {
    const raw = window.localStorage.getItem(LAST_COURSE_STORAGE_KEY)
    if (raw === null) {
      return null
    }
    const parsed: unknown = JSON.parse(raw)
    return isLastVisitedCourse(parsed) ? parsed : null
  } catch {
    return null
  }
}

export function recordLastVisitedCourse(course: {
  readonly id: string
  readonly code: string
  readonly title: string
}): void {
  if (typeof window === 'undefined') {
    return
  }
  const entry: LastVisitedCourse = {
    id: course.id,
    code: course.code,
    title: course.title,
    visitedAt: new Date().toISOString(),
  }
  try {
    window.localStorage.setItem(LAST_COURSE_STORAGE_KEY, JSON.stringify(entry))
  } catch {
    // Ignore storage write errors in restricted browsing contexts.
  }
}
