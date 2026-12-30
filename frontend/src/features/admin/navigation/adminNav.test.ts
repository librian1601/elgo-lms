import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { ADMIN_HUB_CAPABILITIES } from '../../../core/auth/authStore.ts'
import {
  ADMIN_NAV,
  defaultAdminRoute,
  filterAdminNav,
  resolveAdminTrail,
  sectionCapabilities,
} from './adminNav.ts'

/** The visible tree as `section: page, page`. */
function treeOf(capabilities: readonly string[]): readonly string[] {
  return filterAdminNav(capabilities).map(
    (section) => `${section.id}: ${section.pages.map((page) => page.id).join(', ')}`,
  )
}

function crumbsOf(pathname: string): readonly string[] | undefined {
  return resolveAdminTrail(pathname)?.crumbs.map((crumb) => crumb.path)
}

const SYSTEM_ADMIN = [
  'system:manage',
  'user:read',
  'user:manage',
  'role:assign',
  'cohort:view',
  'cohort:manage',
  'category:manage',
]

describe('the registry', () => {
  it('has exactly the five sidebar sections, in order', () => {
    assert.deepEqual(
      ADMIN_NAV.map((section) => section.id),
      ['general', 'appearance', 'users', 'courses', 'system'],
    )
  })

  it('asks for the same capabilities as the route guards in AppRouter', () => {
    const access = Object.fromEntries(
      ADMIN_NAV.flatMap((section) => section.pages.map((page) => [page.path, page.anyOf])),
    )
    assert.deepEqual(access, {
      '/admin/general/language': ['system:manage'],
      '/admin/portal': ['system:manage'],
      '/admin/general/smtp': ['system:manage'],
      '/admin/general/legal': ['system:manage'],
      '/admin/theme': ['system:manage'],
      '/admin/portal/builder': ['system:manage'],
      '/admin/users': ['user:read'],
      '/admin/cohorts': ['cohort:view', 'cohort:manage'],
      '/admin/people/auth': ['system:manage'],
      '/admin/categories': ['category:manage'],
      '/admin/system': ADMIN_HUB_CAPABILITIES,
      '/admin/trash': ['system:manage'],
      '/admin/audit-logs': ['system:manage'],
    })
  })

  it('gives every section and page an address of its own', () => {
    const paths = ADMIN_NAV.flatMap((section) => [
      section.path,
      ...section.pages.map((page) => page.path),
    ])
    assert.equal(new Set(paths).size, paths.length)
  })

  it('starts the tabs of a page at the page itself', () => {
    for (const page of ADMIN_NAV.flatMap((section) => section.pages)) {
      if (page.tabs !== undefined) {
        assert.equal(page.tabs[0]?.path, page.path, page.id)
      }
    }
  })
})

describe('filterAdminNav', () => {
  it('shows a system administrator everything', () => {
    assert.deepEqual(treeOf(SYSTEM_ADMIN), [
      'general: language, portal, smtp, legal',
      'appearance: theme, homepage-builder',
      'users: users, cohorts, auth',
      'courses: categories',
      'system: status, trash, audit',
    ])
  })

  it('shows a category manager the categories and the system status', () => {
    assert.deepEqual(treeOf(['category:manage']), ['courses: categories', 'system: status'])
  })

  it('shows a reader of users only the users', () => {
    assert.deepEqual(treeOf(['user:read']), ['users: users'])
  })

  it('shows the email server and the registration settings only to a system administrator', () => {
    const pagesOf = (capabilities: readonly string[]) =>
      filterAdminNav(capabilities).flatMap((section) => section.pages.map((page) => page.id))
    const everythingElse = SYSTEM_ADMIN.filter((capability) => capability !== 'system:manage')
    for (const page of ['smtp', 'legal', 'auth']) {
      assert.ok(pagesOf(['system:manage']).includes(page), page)
      assert.ok(!pagesOf(everythingElse).includes(page), page)
    }
  })

  it('opens the cohorts to either cohort capability', () => {
    assert.deepEqual(treeOf(['cohort:view']), ['users: cohorts'])
    assert.deepEqual(treeOf(['cohort:manage']), ['users: cohorts', 'system: status'])
  })

  it('hides the users from a manager who cannot list them, as the route does', () => {
    assert.deepEqual(treeOf(['user:manage']), ['system: status'])
  })

  it('shows nothing without an administrative capability', () => {
    assert.deepEqual(treeOf([]), [])
    assert.deepEqual(treeOf(['course:create']), [])
  })

  it('leaves the registry itself untouched', () => {
    filterAdminNav([])
    assert.equal(ADMIN_NAV.length, 5)
    assert.equal(ADMIN_NAV[0]?.pages.length, 4)
  })
})

describe('sectionCapabilities', () => {
  it('opens a section exactly to those who see it in the sidebar', () => {
    const known = [...SYSTEM_ADMIN, 'course:create']
    for (const section of ADMIN_NAV) {
      const opens = sectionCapabilities(section)
      for (const capability of known) {
        const visible = filterAdminNav([capability]).some(({ id }) => id === section.id)
        assert.equal(opens.includes(capability), visible, `${section.id} with ${capability}`)
      }
    }
  })
})

describe('defaultAdminRoute', () => {
  it('leads to the first section open to the user', () => {
    assert.equal(defaultAdminRoute(SYSTEM_ADMIN), '/admin/general')
    assert.equal(defaultAdminRoute(['user:read']), '/admin/people')
    assert.equal(defaultAdminRoute(['category:manage']), '/admin/courses')
    assert.equal(defaultAdminRoute(['role:assign']), '/admin/operations')
  })

  it('is null when no section is open', () => {
    assert.equal(defaultAdminRoute([]), null)
  })
})

describe('resolveAdminTrail', () => {
  it('finds each section at its landing page', () => {
    for (const section of ADMIN_NAV) {
      const trail = resolveAdminTrail(section.path)
      assert.equal(trail?.section.id, section.id)
      assert.equal(trail?.page, null)
      assert.equal(trail?.isExact, true)
      assert.deepEqual(crumbsOf(section.path), [section.path])
    }
  })

  it('finds each page under its section', () => {
    for (const section of ADMIN_NAV) {
      for (const page of section.pages) {
        const trail = resolveAdminTrail(page.path)
        assert.equal(trail?.section.id, section.id, page.path)
        assert.equal(trail?.page?.id, page.id)
        assert.equal(trail?.isExact, true)
        assert.deepEqual(crumbsOf(page.path), [section.path, page.path])
      }
    }
  })

  it('treats the first tab as the page itself', () => {
    const trail = resolveAdminTrail('/admin/general/language')
    assert.equal(trail?.tab?.id, 'institution-language')
    assert.deepEqual(
      trail?.crumbs.map((crumb) => crumb.labelKey),
      ['admin.section.general.title', 'admin.navGeneral'],
    )
  })

  it('places the languages, and their import, in General > General & Language', () => {
    const expected = ['/admin/general', '/admin/general/language', '/admin/languages']
    for (const [pathname, isExact] of [
      ['/admin/languages', true],
      ['/admin/languages/import', false],
    ] as const) {
      const trail = resolveAdminTrail(pathname)
      assert.equal(trail?.section.id, 'general', pathname)
      assert.equal(trail?.page?.id, 'language')
      assert.equal(trail?.tab?.id, 'languages')
      assert.equal(trail?.isExact, isExact)
      assert.deepEqual(crumbsOf(pathname), expected)
    }
  })

  it('places the email server in General and the registration settings in Users', () => {
    for (const [pathname, section, page] of [
      ['/admin/general/smtp', 'general', 'smtp'],
      ['/admin/general/legal', 'general', 'legal'],
      ['/admin/people/auth', 'users', 'auth'],
    ] as const) {
      const trail = resolveAdminTrail(pathname)
      assert.equal(trail?.section.id, section, pathname)
      assert.equal(trail?.page?.id, page)
      assert.equal(trail?.isExact, true)
    }
  })

  it('places the screens below a page under that page', () => {
    const cases = [
      ['/admin/users/new', 'users', 'users'],
      ['/admin/users/import', 'users', 'users'],
      ['/admin/users/123/edit', 'users', 'users'],
      ['/admin/users/123/roles', 'users', 'users'],
      ['/admin/cohorts/123/members', 'users', 'cohorts'],
      ['/admin/categories/123/edit', 'courses', 'categories'],
      ['/admin/portal/announcements/new', 'general', 'portal'],
      ['/admin/portal/agenda/123/edit', 'general', 'portal'],
    ] as const
    for (const [pathname, section, page] of cases) {
      const trail = resolveAdminTrail(pathname)
      assert.equal(trail?.section.id, section, pathname)
      assert.equal(trail?.page?.id, page, pathname)
      assert.equal(trail?.isExact, false, pathname)
    }
    assert.deepEqual(crumbsOf('/admin/users/123/edit'), ['/admin/people', '/admin/users'])
  })

  it('ignores a trailing slash', () => {
    assert.equal(resolveAdminTrail('/admin/users/')?.isExact, true)
  })

  it('matches whole path segments only', () => {
    assert.equal(resolveAdminTrail('/admin/usersettings'), null)
    assert.equal(resolveAdminTrail('/admin/systems'), null)
  })

  it('is null outside the registry', () => {
    for (const pathname of ['/admin', '/admin/', '/', '/dashboard', '/courses/123']) {
      assert.equal(resolveAdminTrail(pathname), null, pathname)
    }
  })
})
