import assert from 'node:assert/strict'
import { afterEach, describe, it } from 'node:test'
import type { MeResponse, SiteSettings, SupportedLocale } from '../../api/types.ts'
import { useAuthStore } from '../auth/authStore.ts'
import {
  extractCourseIdFromPathname,
  resolveEffectiveLocale,
  resolveSiteLocale,
} from './localeResolver.ts'
import { DEFAULT_ACADEMIC_TERM } from './storage.ts'

const BUILTIN_ID: SupportedLocale = {
  code: 'id',
  name: 'Indonesian',
  native_name: 'Bahasa Indonesia',
  bcp47: 'id-ID',
  dir: 'ltr',
  is_builtin: true,
  version: 1,
}

const BUILTIN_EN: SupportedLocale = {
  code: 'en',
  name: 'English',
  native_name: 'English',
  bcp47: 'en-US',
  dir: 'ltr',
  is_builtin: true,
  version: 1,
}

const PACK_AR: SupportedLocale = {
  code: 'ar',
  name: 'Arabic',
  native_name: 'العربية',
  bcp47: 'ar-SA',
  dir: 'rtl',
  is_builtin: false,
  version: 1,
}

const SITE_ID_DEFAULT: SiteSettings = {
  default_locale: 'id',
  supported_locales: [BUILTIN_ID, BUILTIN_EN],
  academic_term: DEFAULT_ACADEMIC_TERM,
}

const SITE_EN_DEFAULT: SiteSettings = {
  default_locale: 'en',
  supported_locales: [BUILTIN_ID, BUILTIN_EN],
  academic_term: DEFAULT_ACADEMIC_TERM,
}

const SITE_WITH_AR: SiteSettings = {
  default_locale: 'id',
  supported_locales: [BUILTIN_ID, BUILTIN_EN, PACK_AR],
  academic_term: DEFAULT_ACADEMIC_TERM,
}

function makeUser(preferredLanguage?: string): MeResponse {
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
    email_verified: true,
    approval_status: 'approved',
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
        courseForceLanguage: 'ar',
        userPreferredLanguage: 'en',
        siteSettings: SITE_WITH_AR,
      }),
      'ar',
    )
  })

  it('uses user.preferred_language (including dynamic packs) when course does not force a language', () => {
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
          userPreferredLanguage: 'ar',
          siteSettings: SITE_WITH_AR,
        }),
        'ar',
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

  it('ignores disabled or unknown dynamic locales and falls back safely down the chain', () => {
    const idOnlySite: SiteSettings = {
      default_locale: 'id',
      supported_locales: [BUILTIN_ID],
      academic_term: DEFAULT_ACADEMIC_TERM,
    }
    assert.equal(
      resolveEffectiveLocale({
        courseForceLanguage: 'ar', // disabled / absent from SITE_ID_DEFAULT
        userPreferredLanguage: 'en',
        siteSettings: SITE_ID_DEFAULT,
      }),
      'en',
    )
    assert.equal(
      resolveEffectiveLocale({
        courseForceLanguage: 'ar',
        userPreferredLanguage: 'ar',
        siteSettings: SITE_ID_DEFAULT,
      }),
      'id',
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
        supported_locales: [BUILTIN_ID],
        academic_term: DEFAULT_ACADEMIC_TERM,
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
        siteSettings: SITE_WITH_AR,
      })
    }

    useAuthStore.getState().clearSession()
    assert.equal(readLocale(), 'id')

    useAuthStore.getState().setSession('token-1', 900, makeUser(undefined))
    assert.equal(readLocale(), 'id')

    useAuthStore.getState().setUser(makeUser('ar'))
    assert.equal(readLocale(), 'ar')

    assert.equal(readLocale('en'), 'en')
    assert.equal(readLocale(null), 'ar')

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
