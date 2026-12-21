export const LAST_COURSE_STORAGE_KEY = 'elgo-lms:last-course:v1'

export interface StorageLike {
  getItem: (key: string) => string | null
  setItem: (key: string, value: string) => void
  removeItem: (key: string) => void
}

export interface LastVisitedCourse {
  readonly userId: string
  readonly id: string
  readonly code: string
  readonly title: string
  readonly visitedAt: string
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isLastVisitedCourse(value: unknown): value is LastVisitedCourse {
  if (!isPlainRecord(value)) {
    return false
  }
  return (
    typeof value['userId'] === 'string' &&
    value['userId'].length > 0 &&
    typeof value['id'] === 'string' &&
    value['id'].length > 0 &&
    typeof value['code'] === 'string' &&
    typeof value['title'] === 'string' &&
    value['title'].length > 0 &&
    typeof value['visitedAt'] === 'string'
  )
}

function getBrowserStorage(): StorageLike | null {
  if (typeof globalThis === 'undefined' || !('localStorage' in globalThis)) {
    return null
  }
  try {
    return globalThis.localStorage
  } catch {
    return null
  }
}

function safeRemove(storage: StorageLike): void {
  try {
    storage.removeItem(LAST_COURSE_STORAGE_KEY)
  } catch {
    // Ignore storage removal errors in restricted browsing contexts.
  }
}

/**
 * Reads the last visited course only when it belongs to `userId`.
 * Corrupt entries or legacy entries missing `userId` are purged immediately.
 */
export function readLastCourse(
  userId: string,
  storage: StorageLike | null = getBrowserStorage(),
): LastVisitedCourse | null {
  const normalizedUserId = userId.trim()
  if (normalizedUserId === '' || storage === null) {
    return null
  }
  try {
    const raw = storage.getItem(LAST_COURSE_STORAGE_KEY)
    if (raw === null) {
      return null
    }
    const parsed: unknown = JSON.parse(raw)
    if (!isLastVisitedCourse(parsed)) {
      // Automatically discard corrupt or legacy entries that lack userId.
      safeRemove(storage)
      return null
    }
    return parsed.userId === normalizedUserId ? parsed : null
  } catch {
    safeRemove(storage)
    return null
  }
}

/**
 * Records the last opened course scoped strictly to the signed-in `userId`.
 */
export function recordLastCourse(
  userId: string,
  course: {
    readonly id: string
    readonly code: string
    readonly title: string
  },
  storage: StorageLike | null = getBrowserStorage(),
): void {
  const normalizedUserId = userId.trim()
  if (normalizedUserId === '' || storage === null) {
    return
  }
  const entry: LastVisitedCourse = {
    userId: normalizedUserId,
    id: course.id,
    code: course.code,
    title: course.title,
    visitedAt: new Date().toISOString(),
  }
  try {
    storage.setItem(LAST_COURSE_STORAGE_KEY, JSON.stringify(entry))
  } catch {
    // Ignore storage write errors in restricted browsing contexts.
  }
}

/** Removes the persisted last visited course entry from browser storage. */
export function clearLastCourse(storage: StorageLike | null = getBrowserStorage()): void {
  if (storage === null) {
    return
  }
  safeRemove(storage)
}
