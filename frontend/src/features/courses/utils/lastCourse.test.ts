import assert from 'node:assert/strict'
import { afterEach, describe, it } from 'node:test'
import type { MeResponse } from '../../../api/types.ts'
import { useAuthStore } from '../../../core/auth/authStore.ts'
import { useEditModeStore } from '../../../core/editmode/editModeStore.ts'
import {
  LAST_COURSE_STORAGE_KEY,
  clearLastCourse,
  readLastCourse,
  recordLastCourse,
} from './lastCourse.ts'
import type { StorageLike } from './lastCourse.ts'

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

function makeUser(id: string, username: string): MeResponse {
  return {
    id,
    email: `${username}@example.test`,
    username,
    first_name: username,
    last_name: 'Tester',
    full_name: `${username} Tester`,
    auth_method: 'manual',
    suspended: false,
    is_active: true,
    force_password_change: false,
    email_visibility: 'course_participants',
    email_verified: true,
    approval_status: 'approved',
    created_at: '2026-12-20T00:00:00Z',
    updated_at: '2026-12-20T00:00:00Z',
    roles: [],
    capabilities: [],
  }
}

const USER_A = '01900000-0000-7000-8000-0000000000aa'
const USER_B = '01900000-0000-7000-8000-0000000000bb'
const SAMPLE_COURSE = {
  id: '01900000-0000-7000-8000-000000000101',
  code: 'CS101',
  title: 'Pengantar Algoritma',
}

describe('lastCourse per-user storage isolation', () => {
  it('returns the stored course for the same user and hides it from another user', () => {
    const storage = createMemoryStorage()

    recordLastCourse(USER_A, SAMPLE_COURSE, storage)

    const forA = readLastCourse(USER_A, storage)
    assert.notEqual(forA, null)
    assert.equal(forA?.userId, USER_A)
    assert.equal(forA?.id, SAMPLE_COURSE.id)
    assert.equal(forA?.code, SAMPLE_COURSE.code)
    assert.equal(forA?.title, SAMPLE_COURSE.title)

    // Reading as a different account must return null.
    assert.equal(readLastCourse(USER_B, storage), null)
  })

  it('rejects and automatically removes legacy entries lacking userId', () => {
    const storage = createMemoryStorage()
    storage.setItem(
      LAST_COURSE_STORAGE_KEY,
      JSON.stringify({
        id: SAMPLE_COURSE.id,
        code: SAMPLE_COURSE.code,
        title: SAMPLE_COURSE.title,
        visitedAt: '2026-12-20T00:00:00Z',
      }),
    )

    assert.equal(readLastCourse(USER_A, storage), null)
    assert.equal(storage.data.has(LAST_COURSE_STORAGE_KEY), false)
  })

  it('purges corrupt JSON and ignores blank userId', () => {
    const storage = createMemoryStorage()
    storage.setItem(LAST_COURSE_STORAGE_KEY, '{not-json')

    assert.equal(readLastCourse(USER_A, storage), null)
    assert.equal(storage.data.has(LAST_COURSE_STORAGE_KEY), false)

    recordLastCourse('   ', SAMPLE_COURSE, storage)
    assert.equal(storage.data.has(LAST_COURSE_STORAGE_KEY), false)
    assert.equal(readLastCourse('   ', storage), null)
  })

  it('clears the entry via clearLastCourse()', () => {
    const storage = createMemoryStorage()
    recordLastCourse(USER_A, SAMPLE_COURSE, storage)
    assert.notEqual(readLastCourse(USER_A, storage), null)

    clearLastCourse(storage)
    assert.equal(storage.data.has(LAST_COURSE_STORAGE_KEY), false)
    assert.equal(readLastCourse(USER_A, storage), null)
  })
})

describe('authStore cross-account cleanup', () => {
  const originalLocalStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')

  afterEach(() => {
    useAuthStore.getState().clearSession()
    if (originalLocalStorage !== undefined) {
      Object.defineProperty(globalThis, 'localStorage', originalLocalStorage)
    } else {
      Reflect.deleteProperty(globalThis, 'localStorage')
    }
  })

  it('clears lastCourse and resets editMode on logout and when switching to a different user', () => {
    const storage = createMemoryStorage()
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      value: storage,
    })

    // User A signs in, enables Edit Mode, and visits a course.
    useAuthStore.getState().setSession('token-a', 900, makeUser(USER_A, 'admin'))
    useEditModeStore.getState().setEnabled(true)
    recordLastCourse(USER_A, SAMPLE_COURSE)
    assert.notEqual(readLastCourse(USER_A), null)
    assert.equal(useEditModeStore.getState().enabled, true)

    // Switching directly to User B clears User A's per-account state.
    useAuthStore.getState().setSession('token-b', 900, makeUser(USER_B, 'student'))
    assert.equal(storage.data.has(LAST_COURSE_STORAGE_KEY), false)
    assert.equal(readLastCourse(USER_A), null)
    assert.equal(readLastCourse(USER_B), null)
    assert.equal(useEditModeStore.getState().enabled, false)

    // User B visits a course, then logs out -> cleared cleanly.
    recordLastCourse(USER_B, SAMPLE_COURSE)
    assert.notEqual(readLastCourse(USER_B), null)
    useAuthStore.getState().clearSession()
    assert.equal(storage.data.has(LAST_COURSE_STORAGE_KEY), false)
    assert.equal(readLastCourse(USER_B), null)
  })
})
