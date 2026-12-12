import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { useAuthStore } from '../auth/authStore.ts'
import {
  EDIT_MODE_STORAGE_KEY,
  createEditModeStore,
  resolveCanEditHere,
  useEditModeStore,
} from './editModeStore.ts'
import type { CourseEditContext, EditModeActor, StorageLike } from './editModeStore.ts'

function createMemoryStorage(): StorageLike & { readonly data: Map<string, string> } {
  const data = new Map<string, string>()
  return {
    data,
    getItem: (key) => data.get(key) ?? null,
    setItem: (key, value) => {
      data.set(key, value)
    },
    removeItem: (key) => {
      data.delete(key)
    },
  }
}

const SYSTEM_ADMIN: EditModeActor = {
  id: '01900000-0000-7000-8000-000000000010',
  capabilities: ['system:manage', 'course:edit', 'activity:manage', 'quiz:manage'],
}

const COURSE_CREATOR: EditModeActor = {
  id: '01900000-0000-7000-8000-000000000020',
  capabilities: ['course:create', 'course:edit', 'course:read'],
}

const TEACHER: EditModeActor = {
  id: '01900000-0000-7000-8000-000000000030',
  capabilities: ['course:read', 'activity:read'],
}

const STUDENT: EditModeActor = {
  id: '01900000-0000-7000-8000-000000000040',
  capabilities: ['course:read', 'activity:read', 'quiz:attempt'],
}

describe('resolveCanEditHere', () => {
  it('hides Edit Mode for anonymous visitors on every page', () => {
    const course: CourseEditContext = {
      courseId: 'course-1',
      createdBy: TEACHER.id,
      hasEditCapability: true,
    }
    assert.equal(resolveCanEditHere(null, null), false)
    assert.equal(resolveCanEditHere(null, course), false)
  })

  it('allows system_admin on global pages and on every course regardless of creator', () => {
    const ownCourse: CourseEditContext = {
      courseId: 'course-admin',
      createdBy: SYSTEM_ADMIN.id,
      hasEditCapability: true,
    }
    const teacherCourse: CourseEditContext = {
      courseId: 'course-teacher',
      createdBy: TEACHER.id,
      hasEditCapability: true,
    }
    assert.equal(resolveCanEditHere(SYSTEM_ADMIN, null), true)
    assert.equal(resolveCanEditHere(SYSTEM_ADMIN, ownCourse), true)
    assert.equal(resolveCanEditHere(SYSTEM_ADMIN, teacherCourse), true)
  })

  it('allows course_creator only inside courses they created with edit capability', () => {
    const ownCourse: CourseEditContext = {
      courseId: 'course-creator-own',
      createdBy: COURSE_CREATOR.id,
      hasEditCapability: true,
    }
    const otherCourse: CourseEditContext = {
      courseId: 'course-other',
      createdBy: SYSTEM_ADMIN.id,
      hasEditCapability: true,
    }
    assert.equal(resolveCanEditHere(COURSE_CREATOR, null), false)
    assert.equal(resolveCanEditHere(COURSE_CREATOR, ownCourse), true)
    assert.equal(resolveCanEditHere(COURSE_CREATOR, otherCourse), false)
  })

  it('allows teacher only inside courses they created with edit capability', () => {
    const ownCourse: CourseEditContext = {
      courseId: 'course-teacher-own',
      createdBy: TEACHER.id,
      hasEditCapability: true,
    }
    const coTaughtCourse: CourseEditContext = {
      courseId: 'course-admin-owned',
      createdBy: SYSTEM_ADMIN.id,
      hasEditCapability: true,
    }
    assert.equal(resolveCanEditHere(TEACHER, null), false)
    assert.equal(resolveCanEditHere(TEACHER, ownCourse), true)
    assert.equal(resolveCanEditHere(TEACHER, coTaughtCourse), false)
  })

  it('never allows students, even if created_by matches without edit capability', () => {
    const normalCourse: CourseEditContext = {
      courseId: 'course-1',
      createdBy: TEACHER.id,
      hasEditCapability: false,
    }
    const demotedCreatorCourse: CourseEditContext = {
      courseId: 'course-2',
      createdBy: STUDENT.id,
      hasEditCapability: false,
    }
    assert.equal(resolveCanEditHere(STUDENT, null), false)
    assert.equal(resolveCanEditHere(STUDENT, normalCourse), false)
    assert.equal(resolveCanEditHere(STUDENT, demotedCreatorCourse), false)
  })
})

describe('editModeStore lifecycle & logout reset', () => {
  it('defaults to OFF and persists toggles to elgo-lms:edit-mode:v1', () => {
    const storage = createMemoryStorage()
    const store = createEditModeStore(storage)

    assert.equal(store.getState().enabled, false)
    assert.equal(storage.data.get(EDIT_MODE_STORAGE_KEY), undefined)

    store.getState().toggleEnabled()
    assert.equal(store.getState().enabled, true)
    assert.equal(storage.data.get(EDIT_MODE_STORAGE_KEY), 'true')

    // Rehydrates from storage on cold start while signed in.
    const rehydrated = createEditModeStore(storage)
    assert.equal(rehydrated.getState().enabled, true)

    store.getState().setEnabled(false)
    assert.equal(store.getState().enabled, false)
    assert.equal(storage.data.get(EDIT_MODE_STORAGE_KEY), undefined)
  })

  it('drops effectiveEditMode when a teacher leaves their own course without losing own preference', () => {
    const storage = createMemoryStorage()
    const store = createEditModeStore(storage)

    const ownCourse: CourseEditContext = {
      courseId: 'course-own',
      createdBy: TEACHER.id,
      hasEditCapability: true,
    }
    store.getState().registerCourseContext(1, ownCourse)
    store.getState().setEnabled(true)

    assert.equal(
      store.getState().enabled && resolveCanEditHere(TEACHER, store.getState().courseContext),
      true,
    )

    // Leaving the course clears context -> effectiveEditMode becomes false automatically.
    store.getState().clearCourseContext(1)
    assert.equal(store.getState().courseContext, null)
    assert.equal(
      store.getState().enabled && resolveCanEditHere(TEACHER, store.getState().courseContext),
      false,
    )
  })

  it('prevents an unmounting view from clearing a newer mounted course context', () => {
    const store = createEditModeStore(createMemoryStorage())
    const courseA: CourseEditContext = {
      courseId: 'course-a',
      createdBy: TEACHER.id,
      hasEditCapability: true,
    }
    const courseB: CourseEditContext = {
      courseId: 'course-b',
      createdBy: SYSTEM_ADMIN.id,
      hasEditCapability: true,
    }

    store.getState().registerCourseContext(1, courseA)
    store.getState().registerCourseContext(2, courseB)
    store.getState().clearCourseContext(1)

    assert.equal(store.getState().courseContext?.courseId, 'course-b')
    store.getState().clearCourseContext(2)
    assert.equal(store.getState().courseContext, null)
  })

  it('resets Edit Mode to OFF and clears context when authStore.clearSession runs on logout', () => {
    useEditModeStore.getState().setEnabled(true)
    useEditModeStore.getState().registerCourseContext(99, {
      courseId: 'course-1',
      createdBy: SYSTEM_ADMIN.id,
      hasEditCapability: true,
    })
    assert.equal(useEditModeStore.getState().enabled, true)
    assert.notEqual(useEditModeStore.getState().courseContext, null)

    useAuthStore.getState().clearSession()

    assert.equal(useEditModeStore.getState().enabled, false)
    assert.equal(useEditModeStore.getState().courseContext, null)
  })
})
