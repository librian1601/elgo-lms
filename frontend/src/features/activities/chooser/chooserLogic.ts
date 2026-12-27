import type { ActivitiesTranslationKey } from '../../../core/i18n/locales/activities.id.ts'
import type { ActivityKind, ActivityModule, ActivityModuleCategory, ActivityModuleList } from '../types.ts'

export type ChooserTab = 'all' | 'activity' | 'resource' | 'starred'

export type ActivityModuleKey =
  | 'assignment'
  | 'quiz'
  | 'file'
  | 'page'
  | 'url'
  | 'text_media'
  | 'folder'
  | 'book'
  | 'forum'
  | 'choice'
  | 'attendance'
  | 'feedback'
  | 'glossary'
  | 'sticky_notes'
  | 'wiki'
  | 'lesson'
  | 'workshop'
  | 'database'
  | 'imscp'
  | 'scorm'
  | 'h5p'

export type ActivityToneToken =
  | 'assignment'
  | 'quiz'
  | 'resource'
  | 'page'
  | 'text_media'
  | 'folder'
  | 'book'
  | 'forum'
  | 'choice'
  | 'attendance'
  | 'feedback'
  | 'glossary'
  | 'sticky_notes'
  | 'wiki'
  | 'lesson'
  | 'workshop'
  | 'database'
  | 'imscp'
  | 'scorm'
  | 'h5p'

export interface ModuleRegistryMeta {
  readonly type: ActivityModuleKey
  readonly tone: ActivityToneToken
  readonly nameKey: ActivitiesTranslationKey
  readonly summaryKey: ActivitiesTranslationKey
  readonly infoKey: ActivitiesTranslationKey
  readonly tipsKey: ActivitiesTranslationKey
  /** Mirrors backend availability: unavailable modules never render in the Chooser. */
  readonly available: boolean
  readonly buildCreateRoute: (courseId: string, sectionId: string) => string
}

export interface ResolvedChooserModule {
  readonly type: ActivityModuleKey
  readonly kind: ActivityKind
  readonly category: ActivityModuleCategory
  readonly defaultOrder: number
  readonly requiredCapability: string
  readonly starred: boolean
  readonly tone: ActivityToneToken
  readonly nameKey: ActivitiesTranslationKey
  readonly summaryKey: ActivitiesTranslationKey
  readonly infoKey: ActivitiesTranslationKey
  readonly tipsKey: ActivitiesTranslationKey
  readonly createRoute: string
}

/** Builds the dedicated create route with sectionId and module type pre-filled. */
export function buildModuleCreateRoute(
  courseId: string,
  sectionId: string,
  moduleType: ActivityModuleKey,
): string {
  return `/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/activities/new?type=${encodeURIComponent(moduleType)}`
}

/**
 * Frontend Activity Registry metadata for all 21 active modules
 * (Core 5 + Wave 1A + Wave 1B + Wave 2A: feedback, glossary + Wave 2B: sticky_notes, wiki + Wave 3: lesson, workshop, database + Wave 4: imscp, scorm, h5p).
 */
export const FRONTEND_MODULE_REGISTRY: Readonly<Record<ActivityModuleKey, ModuleRegistryMeta>> = {
  assignment: {
    type: 'assignment',
    tone: 'assignment',
    nameKey: 'activity.module.assignment.name',
    summaryKey: 'activity.module.assignment.description',
    infoKey: 'activity.module.assignment.info',
    tipsKey: 'activity.module.assignment.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'assignment'),
  },
  quiz: {
    type: 'quiz',
    tone: 'quiz',
    nameKey: 'activity.module.quiz.name',
    summaryKey: 'activity.module.quiz.description',
    infoKey: 'activity.module.quiz.info',
    tipsKey: 'activity.module.quiz.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) => buildModuleCreateRoute(courseId, sectionId, 'quiz'),
  },
  file: {
    type: 'file',
    tone: 'resource',
    nameKey: 'activity.module.file.name',
    summaryKey: 'activity.module.file.description',
    infoKey: 'activity.module.file.info',
    tipsKey: 'activity.module.file.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) => buildModuleCreateRoute(courseId, sectionId, 'file'),
  },
  page: {
    type: 'page',
    tone: 'page',
    nameKey: 'activity.module.page.name',
    summaryKey: 'activity.module.page.description',
    infoKey: 'activity.module.page.info',
    tipsKey: 'activity.module.page.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) => buildModuleCreateRoute(courseId, sectionId, 'page'),
  },
  url: {
    type: 'url',
    tone: 'resource',
    nameKey: 'activity.module.url.name',
    summaryKey: 'activity.module.url.description',
    infoKey: 'activity.module.url.info',
    tipsKey: 'activity.module.url.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) => buildModuleCreateRoute(courseId, sectionId, 'url'),
  },
  text_media: {
    type: 'text_media',
    tone: 'text_media',
    nameKey: 'activity.module.text_media.name',
    summaryKey: 'activity.module.text_media.description',
    infoKey: 'activity.module.text_media.info',
    tipsKey: 'activity.module.text_media.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'text_media'),
  },
  folder: {
    type: 'folder',
    tone: 'folder',
    nameKey: 'activity.module.folder.name',
    summaryKey: 'activity.module.folder.description',
    infoKey: 'activity.module.folder.info',
    tipsKey: 'activity.module.folder.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'folder'),
  },
  book: {
    type: 'book',
    tone: 'book',
    nameKey: 'activity.module.book.name',
    summaryKey: 'activity.module.book.description',
    infoKey: 'activity.module.book.info',
    tipsKey: 'activity.module.book.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) => buildModuleCreateRoute(courseId, sectionId, 'book'),
  },
  forum: {
    type: 'forum',
    tone: 'forum',
    nameKey: 'activity.module.forum.name',
    summaryKey: 'activity.module.forum.description',
    infoKey: 'activity.module.forum.info',
    tipsKey: 'activity.module.forum.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) => buildModuleCreateRoute(courseId, sectionId, 'forum'),
  },
  choice: {
    type: 'choice',
    tone: 'choice',
    nameKey: 'activity.module.choice.name',
    summaryKey: 'activity.module.choice.description',
    infoKey: 'activity.module.choice.info',
    tipsKey: 'activity.module.choice.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'choice'),
  },
  attendance: {
    type: 'attendance',
    tone: 'attendance',
    nameKey: 'activity.module.attendance.name',
    summaryKey: 'activity.module.attendance.description',
    infoKey: 'activity.module.attendance.info',
    tipsKey: 'activity.module.attendance.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'attendance'),
  },
  feedback: {
    type: 'feedback',
    tone: 'feedback',
    nameKey: 'activity.module.feedback.name',
    summaryKey: 'activity.module.feedback.description',
    infoKey: 'activity.module.feedback.info',
    tipsKey: 'activity.module.feedback.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'feedback'),
  },
  glossary: {
    type: 'glossary',
    tone: 'glossary',
    nameKey: 'activity.module.glossary.name',
    summaryKey: 'activity.module.glossary.description',
    infoKey: 'activity.module.glossary.info',
    tipsKey: 'activity.module.glossary.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'glossary'),
  },
  sticky_notes: {
    type: 'sticky_notes',
    tone: 'sticky_notes',
    nameKey: 'activity.module.sticky_notes.name',
    summaryKey: 'activity.module.sticky_notes.description',
    infoKey: 'activity.module.sticky_notes.info',
    tipsKey: 'activity.module.sticky_notes.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'sticky_notes'),
  },
  wiki: {
    type: 'wiki',
    tone: 'wiki',
    nameKey: 'activity.module.wiki.name',
    summaryKey: 'activity.module.wiki.description',
    infoKey: 'activity.module.wiki.info',
    tipsKey: 'activity.module.wiki.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) => buildModuleCreateRoute(courseId, sectionId, 'wiki'),
  },
  lesson: {
    type: 'lesson',
    tone: 'lesson',
    nameKey: 'activity.module.lesson.name',
    summaryKey: 'activity.module.lesson.description',
    infoKey: 'activity.module.lesson.info',
    tipsKey: 'activity.module.lesson.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) => buildModuleCreateRoute(courseId, sectionId, 'lesson'),
  },
  workshop: {
    type: 'workshop',
    tone: 'workshop',
    nameKey: 'activity.module.workshop.name',
    summaryKey: 'activity.module.workshop.description',
    infoKey: 'activity.module.workshop.info',
    tipsKey: 'activity.module.workshop.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'workshop'),
  },
  database: {
    type: 'database',
    tone: 'database',
    nameKey: 'activity.module.database.name',
    summaryKey: 'activity.module.database.description',
    infoKey: 'activity.module.database.info',
    tipsKey: 'activity.module.database.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'database'),
  },
  imscp: {
    type: 'imscp',
    tone: 'imscp',
    nameKey: 'activity.module.imscp.name',
    summaryKey: 'activity.module.imscp.description',
    infoKey: 'activity.module.imscp.info',
    tipsKey: 'activity.module.imscp.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'imscp'),
  },
  scorm: {
    type: 'scorm',
    tone: 'scorm',
    nameKey: 'activity.module.scorm.name',
    summaryKey: 'activity.module.scorm.description',
    infoKey: 'activity.module.scorm.info',
    tipsKey: 'activity.module.scorm.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) =>
      buildModuleCreateRoute(courseId, sectionId, 'scorm'),
  },
  h5p: {
    type: 'h5p',
    tone: 'h5p',
    nameKey: 'activity.module.h5p.name',
    summaryKey: 'activity.module.h5p.description',
    infoKey: 'activity.module.h5p.info',
    tipsKey: 'activity.module.h5p.tips',
    available: true,
    buildCreateRoute: (courseId, sectionId) => buildModuleCreateRoute(courseId, sectionId, 'h5p'),
  },
}

export function isActivityModuleKey(value: string | null): value is ActivityModuleKey {
  return value !== null && Object.hasOwn(FRONTEND_MODULE_REGISTRY, value)
}

export interface ResolveChooserOptions {
  readonly courseId: string
  readonly sectionId: string
  readonly canManageActivities: boolean
  readonly canManageQuizzes: boolean
  readonly registry?: Readonly<Record<string, ModuleRegistryMeta>>
}

function callerHasModuleCapability(
  requiredCapability: string,
  canManageActivities: boolean,
  canManageQuizzes: boolean,
): boolean {
  if (requiredCapability === 'quiz:manage') {
    return canManageActivities && canManageQuizzes
  }
  if (requiredCapability === 'activity:manage') {
    return canManageActivities
  }
  return canManageActivities
}

/**
 * Merges server Activity Registry modules with frontend registry metadata.
 * Only modules that exist in both registries, have `available === true`, and
 * match the caller's course capabilities are returned, sorted deterministically.
 */
export function resolveChooserModules(
  serverModules: readonly ActivityModule[],
  options: ResolveChooserOptions,
): readonly ResolvedChooserModule[] {
  const registry: Readonly<Record<string, ModuleRegistryMeta>> =
    options.registry ?? FRONTEND_MODULE_REGISTRY
  const resolved: ResolvedChooserModule[] = []

  for (const mod of serverModules) {
    const meta = Object.hasOwn(registry, mod.type) ? registry[mod.type] : undefined
    if (meta === undefined || !meta.available) {
      continue
    }
    if (
      !callerHasModuleCapability(
        mod.required_capability,
        options.canManageActivities,
        options.canManageQuizzes,
      )
    ) {
      continue
    }
    resolved.push({
      type: meta.type,
      kind: mod.kind,
      category: mod.category,
      defaultOrder: mod.default_order,
      requiredCapability: mod.required_capability,
      starred: mod.starred,
      tone: meta.tone,
      nameKey: meta.nameKey,
      summaryKey: meta.summaryKey,
      infoKey: meta.infoKey,
      tipsKey: meta.tipsKey,
      createRoute: meta.buildCreateRoute(options.courseId, options.sectionId),
    })
  }

  return resolved.toSorted((a, b) =>
    a.defaultOrder !== b.defaultOrder
      ? a.defaultOrder - b.defaultOrder
      : a.type.localeCompare(b.type),
  )
}

export interface FilterChooserOptions {
  readonly tab: ChooserTab
  readonly query: string
  readonly getSearchText: (mod: ResolvedChooserModule) => string
}

/** Filters chooser modules by active tab and instant search query. */
export function filterChooserModules(
  modules: readonly ResolvedChooserModule[],
  options: FilterChooserOptions,
): readonly ResolvedChooserModule[] {
  const needle = options.query.trim().toLocaleLowerCase()
  return modules.filter((mod) => {
    if (options.tab === 'activity' && mod.category !== 'activity') {
      return false
    }
    if (options.tab === 'resource' && mod.category !== 'resource') {
      return false
    }
    if (options.tab === 'starred' && !mod.starred) {
      return false
    }
    if (needle === '') {
      return true
    }
    return options.getSearchText(mod).toLocaleLowerCase().includes(needle)
  })
}

/** Immutably applies an optimistic star toggle to cached ActivityModuleList data. */
export function applyOptimisticModuleStar(
  list: ActivityModuleList,
  moduleType: string,
  starred: boolean,
): ActivityModuleList {
  return {
    items: list.items.map((item) =>
      item.type === moduleType ? { ...item, starred } : item,
    ),
  }
}
