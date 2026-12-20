import assert from 'node:assert/strict'
import { afterEach, describe, it } from 'node:test'
import type { MeResponse, SiteSettings } from '../../api/types.ts'
import { useAuthStore } from '../auth/authStore.ts'
import {
  extractCourseIdFromPathname,
  resolveEffectiveLocale,
  resolveSiteLocale,
} from './localeResolver.ts'

const SITE_ID_DEFAULT: SiteSettings = {
  default_locale: 'id',
  supported_locales: ['id', 'en'],
}

const SITE_EN_DEFAULT: SiteSettings = {
  default_locale: 'en',
  supported_locales: ['id', 'en'],
}

function makeUser(preferredLanguage?: 'id' | 'en'): MeResponse {
  return {
    id: '01900000-0000-7000-8000-000000000040',
    email: 'ani@example.test',
    username: 'ani',
    first_name: 'Ani',
    last_name: 'Wijaya',
    full_name: 'Ani Wijaya',
    auth_method: 'manual',
    suspended: false,
    is_active: true,
    force_password_change: false,
    email_visibility: 'course_participants',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    roles: [],
    capabilities: [],
    ...(preferredLanguage !== undefined ? { preferred_language: preferredLanguage } : {}),
  }
}

describe('resolveEffectiveLocale priority order', () => {
  it('prioritizes course.force_language over user.preferred_language and site default', () => {
    assert.equal(
      resolveEffectiveLocale({
        courseForceLanguage: 'en',
        userPreferredLanguage: 'id',
        siteSettings: SITE_ID_DEFAULT,
      }),
      'en',
    )
    assert.equal(
      resolveEffectiveLocale({
        courseForceLanguage: 'id',
        userPreferredLanguage: 'en',
        siteSettings: SITE_EN_DEFAULT,
      }),
      'id',
    )
  })

  it('uses user.preferred_language when course does not force a language', () => {
    for (const courseForceLanguage of [undefined, null, '']) {
      assert.equal(
        resolveEffectiveLocale({
          courseForceLanguage,
          userPreferredLanguage: 'en',
          siteSettings: SITE_ID_DEFAULT,
        }),
        'en',
      )
      assert.equal(
        resolveEffectiveLocale({
          courseForceLanguage,
          userPreferredLanguage: 'id',
          siteSettings: SITE_EN_DEFAULT,
        }),
        'id',
      )
    }
  })

  it('falls back to site.default_locale when logged out or user has no saved preference', () => {
    assert.equal(
      resolveEffectiveLocale({
        courseForceLanguage: null,
        userPreferredLanguage: undefined,
        siteSettings: SITE_ID_DEFAULT,
      }),
      'id',
    )
    assert.equal(
      resolveEffectiveLocale({
        courseForceLanguage: '',
        userPreferredLanguage: null,
        siteSettings: SITE_EN_DEFAULT,
      }),
      'en',
    )
  })

  it('ignores unsupported or unknown locale values and continues down the chain', () => {
    const idOnlySite: SiteSettings = {
      default_locale: 'id',
      supported_locales: ['id'],
    }
    assert.equal(
      resolveEffectiveLocale({
        courseForceLanguage: 'fr',
        userPreferredLanguage: 'en',
        siteSettings: SITE_ID_DEFAULT,
      }),
      'en',
    )
    assert.equal(
      resolveEffectiveLocale({
        courseForceLanguage: 'en',
        userPreferredLanguage: 'en',
        siteSettings: idOnlySite,
      }),
      'id',
    )
    assert.equal(
      resolveSiteLocale({
        default_locale: 'en',
        supported_locales: ['id'],
      }),
      'id',
    )
  })

  it('switches immediately on profile language save and reverts to site default after logout', () => {
    const readLocale = (courseForceLanguage: string | null = null) => {
      const state = useAuthStore.getState()
      const userPreferredLanguage =
        state.status === 'authenticated' ? state.user?.preferred_language : undefined
      return resolveEffectiveLocale({
        courseForceLanguage,
        userPreferredLanguage,
        siteSettings: SITE_ID_DEFAULT,
      })
    }

    // Guest: uses site default ('id').
    useAuthStore.getState().clearSession()
    assert.equal(readLocale(), 'id')

    // Signed in without saved profile preference: still follows site default ('id').
    useAuthStore.getState().setSession('token-1', 900, makeUser(undefined))
    assert.equal(readLocale(), 'id')

    // User saves preferred_language = 'en' in /account/profile: switches immediately.
    useAuthStore.getState().setUser(makeUser('en'))
    assert.equal(readLocale(), 'en')

    // Entering a course that forces 'id' overrides user preference.
    assert.equal(readLocale('id'), 'id')

    // Leaving that course returns to user preference ('en').
    assert.equal(readLocale(null), 'en')

    // Logout clears authStore.user and reverts to site default ('id').
    useAuthStore.getState().clearSession()
    assert.equal(readLocale(), 'id')
  })
})

describe('extractCourseIdFromPathname', () => {
  it('extracts course IDs from workspace, activity, exam, settings, and gradebook routes', () => {
    const id = '01900000-0000-7000-8000-000000000099'
    assert.equal(extractCourseIdFromPathname(`/courses/${id}`), id)
    assert.equal(extractCourseIdFromPathname(`/courses/${id}/`), id)
    assert.equal(extractCourseIdFromPathname(`/courses/${id}/settings`), id)
    assert.equal(extractCourseIdFromPathname(`/courses/${id}/activities/act-1`), id)
    assert.equal(extractCourseIdFromPathname(`/courses/${id}/quizzes/q-1/attempts/a-1`), id)
    assert.equal(extractCourseIdFromPathname(`/courses/${id}/gradebook/settings`), id)
  })

  it('returns null outside course workspaces', () => {
    assert.equal(extractCourseIdFromPathname('/'), null)
    assert.equal(extractCourseIdFromPathname('/courses'), null)
    assert.equal(extractCourseIdFromPathname('/courses/'), null)
    assert.equal(extractCourseIdFromPathname('/courses/new'), null)
    assert.equal(extractCourseIdFromPathname('/dashboard'), null)
    assert.equal(extractCourseIdFromPathname('/account/profile'), null)
    assert.equal(extractCourseIdFromPathname('/admin/general'), null)
  })
})

afterEach(() => {
  useAuthStore.getState().clearSession()
})
