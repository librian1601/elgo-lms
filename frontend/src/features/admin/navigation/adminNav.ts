import {
  Activity,
  FolderKanban,
  FolderTree,
  Globe,
  LayoutTemplate,
  Mail,
  Megaphone,
  Palette,
  Scale,
  ScrollText,
  Server,
  SlidersHorizontal,
  SwatchBook,
  Trash2,
  UserCog,
  UserPlus,
  Users,
  UsersRound,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import { ADMIN_HUB_CAPABILITIES } from '../../../core/auth/authStore.ts'
import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import { COHORTS_ROUTE } from '../../cohorts/utils/routes.ts'
import { CATEGORIES_ROUTE } from '../../courses/utils/routes.ts'
import { USERS_ROUTE } from '../../iam/utils/routes.ts'
import { ADMIN_PORTAL_ROUTE, HOMEPAGE_BUILDER_ROUTE } from '../../portal/utils/routes.ts'
import {
  AUDIT_LOGS_ROUTE,
  AUTH_SETTINGS_ROUTE,
  GENERAL_LANGUAGE_ROUTE,
  LANGUAGES_ROUTE,
  LEGAL_PAGES_ROUTE,
  SMTP_ROUTE,
  SYSTEM_STATUS_ROUTE,
  THEME_ROUTE,
  TRASH_ROUTE,
} from '../utils/routes.ts'

export type AdminSectionId = 'general' | 'appearance' | 'users' | 'courses' | 'system'

/** One part of a page, with an address of its own. It shares the page's access. */
export interface AdminNavTab {
  readonly id: string
  readonly path: string
  readonly labelKey: TranslationKey
}

export interface AdminNavPage {
  readonly id: string
  readonly path: string
  readonly labelKey: TranslationKey
  readonly descriptionKey: TranslationKey
  readonly icon: LucideIcon
  /** Any one of these opens the page: the same rule as its route guard in AppRouter. */
  readonly anyOf: readonly string[]
  /** The first tab has the page's own path. */
  readonly tabs?: readonly AdminNavTab[]
}

/** A sidebar entry. It has no capability of its own: it shows when one of its pages does. */
export interface AdminNavSection {
  readonly id: AdminSectionId
  /** The section's landing page, which must not be the path of any page. */
  readonly path: string
  readonly labelKey: TranslationKey
  readonly descriptionKey: TranslationKey
  readonly icon: LucideIcon
  readonly pages: readonly AdminNavPage[]
}

/**
 * Site Administration, in display order. The sidebar, the section pages and
 * their routes, the tabs and the breadcrumbs are all read from here: a new page
 * needs an entry below and its own route in AppRouter.
 */
export const ADMIN_NAV: readonly AdminNavSection[] = [
  {
    id: 'general',
    path: '/admin/general',
    labelKey: 'admin.section.general.title',
    descriptionKey: 'admin.section.general.description',
    icon: SlidersHorizontal,
    pages: [
      {
        id: 'language',
        path: GENERAL_LANGUAGE_ROUTE,
        labelKey: 'admin.navGeneral',
        descriptionKey: 'admin.page.language.description',
        icon: Globe,
        anyOf: ['system:manage'],
        tabs: [
          {
            id: 'institution-language',
            path: GENERAL_LANGUAGE_ROUTE,
            labelKey: 'admin.navInstitutionLanguage',
          },
          { id: 'languages', path: LANGUAGES_ROUTE, labelKey: 'admin.navLanguages' },
        ],
      },
      {
        id: 'portal',
        path: ADMIN_PORTAL_ROUTE,
        labelKey: 'portal.admin.nav',
        descriptionKey: 'admin.page.portal.description',
        icon: Megaphone,
        anyOf: ['system:manage'],
      },
      {
        id: 'smtp',
        path: SMTP_ROUTE,
        labelKey: 'admin.navSmtp',
        descriptionKey: 'admin.page.smtp.description',
        icon: Mail,
        anyOf: ['system:manage'],
      },
      {
        id: 'legal',
        path: LEGAL_PAGES_ROUTE,
        labelKey: 'admin.navLegal',
        descriptionKey: 'admin.page.legal.description',
        icon: Scale,
        anyOf: ['system:manage'],
      },
    ],
  },
  {
    id: 'appearance',
    path: '/admin/appearance',
    labelKey: 'admin.section.appearance.title',
    descriptionKey: 'admin.section.appearance.description',
    icon: Palette,
    pages: [
      {
        id: 'theme',
        path: THEME_ROUTE,
        labelKey: 'admin.navTheme',
        descriptionKey: 'admin.page.theme.description',
        icon: SwatchBook,
        anyOf: ['system:manage'],
      },
      {
        id: 'homepage-builder',
        path: HOMEPAGE_BUILDER_ROUTE,
        labelKey: 'admin.navHomepageBuilder',
        descriptionKey: 'admin.page.homepageBuilder.description',
        icon: LayoutTemplate,
        anyOf: ['system:manage'],
      },
    ],
  },
  {
    id: 'users',
    path: '/admin/people',
    labelKey: 'admin.section.users.title',
    descriptionKey: 'admin.section.users.description',
    icon: Users,
    pages: [
      {
        id: 'users',
        path: USERS_ROUTE,
        labelKey: 'admin.navUsers',
        descriptionKey: 'admin.page.users.description',
        icon: UserCog,
        anyOf: ['user:read'],
      },
      {
        id: 'cohorts',
        path: COHORTS_ROUTE,
        labelKey: 'admin.navCohorts',
        descriptionKey: 'admin.page.cohorts.description',
        icon: UsersRound,
        anyOf: ['cohort:view', 'cohort:manage'],
      },
      {
        id: 'auth',
        path: AUTH_SETTINGS_ROUTE,
        labelKey: 'admin.navAuth',
        descriptionKey: 'admin.page.auth.description',
        icon: UserPlus,
        anyOf: ['system:manage'],
      },
    ],
  },
  {
    id: 'courses',
    path: '/admin/courses',
    labelKey: 'admin.section.courses.title',
    descriptionKey: 'admin.section.courses.description',
    icon: FolderKanban,
    pages: [
      {
        id: 'categories',
        path: CATEGORIES_ROUTE,
        labelKey: 'admin.navCategories',
        descriptionKey: 'admin.page.categories.description',
        icon: FolderTree,
        anyOf: ['category:manage'],
      },
    ],
  },
  {
    id: 'system',
    // Not /admin/system, which is the address of the System Status page.
    path: '/admin/operations',
    labelKey: 'admin.section.system.title',
    descriptionKey: 'admin.section.system.description',
    icon: Server,
    pages: [
      {
        id: 'status',
        path: SYSTEM_STATUS_ROUTE,
        labelKey: 'admin.navSystem',
        descriptionKey: 'admin.page.status.description',
        icon: Activity,
        anyOf: ADMIN_HUB_CAPABILITIES,
      },
      {
        id: 'trash',
        path: TRASH_ROUTE,
        labelKey: 'admin.navTrash',
        descriptionKey: 'admin.page.trash.description',
        icon: Trash2,
        anyOf: ['system:manage'],
      },
      {
        id: 'audit',
        path: AUDIT_LOGS_ROUTE,
        labelKey: 'admin.navAudit',
        descriptionKey: 'admin.page.audit.description',
        icon: ScrollText,
        anyOf: ['system:manage'],
      },
    ],
  },
]

export function canOpenAdminPage(page: AdminNavPage, capabilities: readonly string[]): boolean {
  return page.anyOf.some((capability) => capabilities.includes(capability))
}

/** The sections and pages these capabilities open; a section left without pages is dropped. */
export function filterAdminNav(capabilities: readonly string[]): readonly AdminNavSection[] {
  return ADMIN_NAV.map((section) => ({
    ...section,
    pages: section.pages.filter((page) => canOpenAdminPage(page, capabilities)),
  })).filter((section) => section.pages.length > 0)
}

/** Any one of these opens the section's landing page. */
export function sectionCapabilities(section: AdminNavSection): readonly string[] {
  return [...new Set(section.pages.flatMap((page) => page.anyOf))]
}

/** Where `/admin` leads: the first section open to the user, or null when none is. */
export function defaultAdminRoute(capabilities: readonly string[]): string | null {
  return filterAdminNav(capabilities)[0]?.path ?? null
}

export interface AdminCrumb {
  readonly path: string
  readonly labelKey: TranslationKey
}

export interface AdminTrail {
  readonly section: AdminNavSection
  /** Null on the section's landing page. */
  readonly page: AdminNavPage | null
  /** Null when the page has no tabs. */
  readonly tab: AdminNavTab | null
  /** From the section down. A page's first tab is the page itself, so it adds no crumb. */
  readonly crumbs: readonly AdminCrumb[]
  /** False on a screen below the last crumb, such as a form. */
  readonly isExact: boolean
}

type TrailEntry = Omit<AdminTrail, 'isExact'> & { readonly path: string }

function pageEntries(section: AdminNavSection, page: AdminNavPage): readonly TrailEntry[] {
  const tabs = page.tabs ?? []
  const crumbs = [section, page]
  return [
    {
      section,
      page,
      tab: tabs.find((tab) => tab.path === page.path) ?? null,
      crumbs,
      path: page.path,
    },
    ...tabs
      .filter((tab) => tab.path !== page.path)
      .map((tab) => ({ section, page, tab, crumbs: [...crumbs, tab], path: tab.path })),
  ]
}

const TRAIL_ENTRIES: readonly TrailEntry[] = ADMIN_NAV.flatMap((section) => [
  { section, page: null, tab: null, crumbs: [section], path: section.path },
  ...section.pages.flatMap((page) => pageEntries(section, page)),
])

/**
 * Where a pathname sits in Site Administration, forms and other screens below a
 * page included. Null outside the registry, `/admin` itself included.
 */
export function resolveAdminTrail(pathname: string): AdminTrail | null {
  const current = pathname.replace(/\/+$/, '')
  let closest: TrailEntry | null = null
  for (const entry of TRAIL_ENTRIES) {
    const matches = current === entry.path || current.startsWith(`${entry.path}/`)
    if (matches && (closest === null || entry.path.length > closest.path.length)) {
      closest = entry
    }
  }
  if (closest === null) {
    return null
  }
  const { path, ...trail } = closest
  return { ...trail, isExact: current === path }
}
