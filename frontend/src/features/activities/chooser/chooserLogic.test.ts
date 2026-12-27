import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { activitiesEnMessages } from '../../../core/i18n/locales/activities.en.ts'
import { activitiesIdMessages } from '../../../core/i18n/locales/activities.id.ts'
import { isActivityModule, isActivityModuleList } from '../guards.ts'
import type { ActivityModule, ActivityModuleList } from '../types.ts'
import {
  applyOptimisticModuleStar,
  buildModuleCreateRoute,
  filterChooserModules,
  FRONTEND_MODULE_REGISTRY,
  isActivityModuleKey,
  resolveChooserModules,
} from './chooserLogic.ts'
import type { ModuleRegistryMeta } from './chooserLogic.ts'

const SERVER_MODULES: readonly ActivityModule[] = [
  {
    type: 'url',
    kind: 'resource',
    category: 'resource',
    default_order: 50,
    name_key: 'activity.module.url.name',
    description_key: 'activity.module.url.description',
    tips_key: 'activity.module.url.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'assignment',
    kind: 'assignment',
    category: 'activity',
    default_order: 10,
    name_key: 'activity.module.assignment.name',
    description_key: 'activity.module.assignment.description',
    tips_key: 'activity.module.assignment.tips',
    required_capability: 'activity:manage',
    starred: true,
  },
  {
    type: 'quiz',
    kind: 'quiz',
    category: 'activity',
    default_order: 20,
    name_key: 'activity.module.quiz.name',
    description_key: 'activity.module.quiz.description',
    tips_key: 'activity.module.quiz.tips',
    required_capability: 'quiz:manage',
    starred: false,
  },
  {
    type: 'file',
    kind: 'resource',
    category: 'resource',
    default_order: 30,
    name_key: 'activity.module.file.name',
    description_key: 'activity.module.file.description',
    tips_key: 'activity.module.file.tips',
    required_capability: 'activity:manage',
    starred: true,
  },
  {
    type: 'page',
    kind: 'page',
    category: 'resource',
    default_order: 40,
    name_key: 'activity.module.page.name',
    description_key: 'activity.module.page.description',
    tips_key: 'activity.module.page.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'book',
    kind: 'book',
    category: 'resource',
    default_order: 80,
    name_key: 'activity.module.book.name',
    description_key: 'activity.module.book.description',
    tips_key: 'activity.module.book.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'text_media',
    kind: 'text_media',
    category: 'resource',
    default_order: 60,
    name_key: 'activity.module.text_media.name',
    description_key: 'activity.module.text_media.description',
    tips_key: 'activity.module.text_media.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'folder',
    kind: 'folder',
    category: 'resource',
    default_order: 70,
    name_key: 'activity.module.folder.name',
    description_key: 'activity.module.folder.description',
    tips_key: 'activity.module.folder.tips',
    required_capability: 'activity:manage',
    starred: true,
  },
  {
    type: 'forum',
    kind: 'forum',
    category: 'activity',
    default_order: 90,
    name_key: 'activity.module.forum.name',
    description_key: 'activity.module.forum.description',
    tips_key: 'activity.module.forum.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'choice',
    kind: 'choice',
    category: 'activity',
    default_order: 100,
    name_key: 'activity.module.choice.name',
    description_key: 'activity.module.choice.description',
    tips_key: 'activity.module.choice.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'attendance',
    kind: 'attendance',
    category: 'activity',
    default_order: 110,
    name_key: 'activity.module.attendance.name',
    description_key: 'activity.module.attendance.description',
    tips_key: 'activity.module.attendance.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'feedback',
    kind: 'feedback',
    category: 'activity',
    default_order: 120,
    name_key: 'activity.module.feedback.name',
    description_key: 'activity.module.feedback.description',
    tips_key: 'activity.module.feedback.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'glossary',
    kind: 'glossary',
    category: 'activity',
    default_order: 130,
    name_key: 'activity.module.glossary.name',
    description_key: 'activity.module.glossary.description',
    tips_key: 'activity.module.glossary.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'sticky_notes',
    kind: 'sticky_notes',
    category: 'activity',
    default_order: 140,
    name_key: 'activity.module.sticky_notes.name',
    description_key: 'activity.module.sticky_notes.description',
    tips_key: 'activity.module.sticky_notes.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'wiki',
    kind: 'wiki',
    category: 'activity',
    default_order: 150,
    name_key: 'activity.module.wiki.name',
    description_key: 'activity.module.wiki.description',
    tips_key: 'activity.module.wiki.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'lesson',
    kind: 'lesson',
    category: 'activity',
    default_order: 160,
    name_key: 'activity.module.lesson.name',
    description_key: 'activity.module.lesson.description',
    tips_key: 'activity.module.lesson.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'workshop',
    kind: 'workshop',
    category: 'activity',
    default_order: 170,
    name_key: 'activity.module.workshop.name',
    description_key: 'activity.module.workshop.description',
    tips_key: 'activity.module.workshop.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'database',
    kind: 'database',
    category: 'activity',
    default_order: 180,
    name_key: 'activity.module.database.name',
    description_key: 'activity.module.database.description',
    tips_key: 'activity.module.database.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'imscp',
    kind: 'imscp',
    category: 'resource',
    default_order: 190,
    name_key: 'activity.module.imscp.name',
    description_key: 'activity.module.imscp.description',
    tips_key: 'activity.module.imscp.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'scorm',
    kind: 'scorm',
    category: 'activity',
    default_order: 200,
    name_key: 'activity.module.scorm.name',
    description_key: 'activity.module.scorm.description',
    tips_key: 'activity.module.scorm.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
  {
    type: 'h5p',
    kind: 'h5p',
    category: 'activity',
    default_order: 210,
    name_key: 'activity.module.h5p.name',
    description_key: 'activity.module.h5p.description',
    tips_key: 'activity.module.h5p.tips',
    required_capability: 'activity:manage',
    starred: false,
  },
]

describe('activity module runtime type guards', () => {
  it('validates ActivityModule and ActivityModuleList payloads', () => {
    const first = SERVER_MODULES[0]
    assert.ok(first !== undefined)
    assert.equal(isActivityModule(first), true)
    assert.equal(isActivityModule({ ...first, category: 'invalid' }), false)
    assert.equal(isActivityModule({ ...first, starred: 'yes' }), false)
    assert.equal(isActivityModuleList({ items: [...SERVER_MODULES] }), true)
    assert.equal(isActivityModuleList({ items: [{ type: 'broken' }] }), false)
  })
})

describe('resolveChooserModules & availability enforcement', () => {
  it('sorts modules by default_order and builds pre-filled create routes', () => {
    const resolved = resolveChooserModules(SERVER_MODULES, {
      courseId: 'course-1',
      sectionId: 'sec-2',
      canManageActivities: true,
      canManageQuizzes: true,
    })

    assert.deepEqual(
      resolved.map((m) => m.type),
      [
        'assignment',
        'quiz',
        'file',
        'page',
        'url',
        'text_media',
        'folder',
        'book',
        'forum',
        'choice',
        'attendance',
        'feedback',
        'glossary',
        'sticky_notes',
        'wiki',
        'lesson',
        'workshop',
        'database',
        'imscp',
        'scorm',
        'h5p',
      ],
    )
    assert.equal(
      resolved[0]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=assignment',
    )
    assert.equal(
      resolved[5]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=text_media',
    )
    assert.equal(
      resolved[6]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=folder',
    )
    assert.equal(
      resolved[7]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=book',
    )
    assert.equal(
      resolved[8]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=forum',
    )
    assert.equal(
      resolved[9]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=choice',
    )
    assert.equal(
      resolved[10]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=attendance',
    )
    assert.equal(
      resolved[11]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=feedback',
    )
    assert.equal(
      resolved[12]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=glossary',
    )
    assert.equal(
      resolved[13]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=sticky_notes',
    )
    assert.equal(
      resolved[14]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=wiki',
    )
    assert.equal(
      resolved[15]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=lesson',
    )
    assert.equal(
      resolved[16]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=workshop',
    )
    assert.equal(
      resolved[17]?.createRoute,
      '/courses/course-1/sections/sec-2/activities/new?type=database',
    )
    assert.equal(
      buildModuleCreateRoute('c/1', 's/2', 'quiz'),
      '/courses/c%2F1/sections/s%2F2/activities/new?type=quiz',
    )
  })

  it('never renders a registered-but-unavailable fixture module or unregistered server module', () => {
    const unavailableFixtureRegistry: Readonly<Record<string, ModuleRegistryMeta>> = {
      ...FRONTEND_MODULE_REGISTRY,
      page: {
        ...FRONTEND_MODULE_REGISTRY.page,
        available: false,
      },
    }

    const withUnregistered: readonly ActivityModule[] = [
      ...SERVER_MODULES,
      {
        // No module has this type: every real one is registered.
        type: 'synthetic_unregistered',
        kind: 'resource',
        category: 'activity',
        default_order: 220,
        name_key: 'activity.module.synthetic_unregistered.name',
        description_key: 'activity.module.synthetic_unregistered.description',
        tips_key: 'activity.module.synthetic_unregistered.tips',
        required_capability: 'activity:manage',
        starred: false,
      },
    ]

    const resolved = resolveChooserModules(withUnregistered, {
      courseId: 'c1',
      sectionId: 's1',
      canManageActivities: true,
      canManageQuizzes: true,
      registry: unavailableFixtureRegistry,
    })

    assert.deepEqual(
      resolved.map((m) => m.type),
      [
        'assignment',
        'quiz',
        'file',
        'url',
        'text_media',
        'folder',
        'book',
        'forum',
        'choice',
        'attendance',
        'feedback',
        'glossary',
        'sticky_notes',
        'wiki',
        'lesson',
        'workshop',
        'database',
        'imscp',
        'scorm',
        'h5p',
      ],
    )
  })

  it('filters quiz when caller lacks quiz:manage capability', () => {
    const resolved = resolveChooserModules(SERVER_MODULES, {
      courseId: 'c1',
      sectionId: 's1',
      canManageActivities: true,
      canManageQuizzes: false,
    })

    assert.deepEqual(
      resolved.map((m) => m.type),
      [
        'assignment',
        'file',
        'page',
        'url',
        'text_media',
        'folder',
        'book',
        'forum',
        'choice',
        'attendance',
        'feedback',
        'glossary',
        'sticky_notes',
        'wiki',
        'lesson',
        'workshop',
        'database',
        'imscp',
        'scorm',
        'h5p',
      ],
    )
  })
})

describe('filterChooserModules & search', () => {
  const resolved = resolveChooserModules(SERVER_MODULES, {
    courseId: 'c1',
    sectionId: 's1',
    canManageActivities: true,
    canManageQuizzes: true,
  })

  it('filters cleanly across All, Activities, Resources, and Starred tabs', () => {
    const allText = (m: (typeof resolved)[number]) =>
      `${activitiesIdMessages[m.nameKey]} ${activitiesIdMessages[m.summaryKey]}`

    assert.equal(filterChooserModules(resolved, { tab: 'all', query: '', getSearchText: allText }).length, 21)
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: '', getSearchText: allText }).map(
        (m) => m.type,
      ),
      ['assignment', 'quiz', 'forum', 'choice', 'attendance', 'feedback', 'glossary', 'sticky_notes', 'wiki', 'lesson', 'workshop', 'database', 'scorm', 'h5p'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'resource', query: '', getSearchText: allText }).map(
        (m) => m.type,
      ),
      ['file', 'page', 'url', 'text_media', 'folder', 'book', 'imscp'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'starred', query: '', getSearchText: allText }).map(
        (m) => m.type,
      ),
      ['assignment', 'file', 'folder'],
    )
  })

  it('matches instant search case-insensitively on Indonesian and English copy', () => {
    const idSearch = (m: (typeof resolved)[number]) =>
      `${activitiesIdMessages[m.nameKey]} ${activitiesIdMessages[m.summaryKey]} ${activitiesIdMessages[m.infoKey]}`
    const enSearch = (m: (typeof resolved)[number]) =>
      `${activitiesEnMessages[m.nameKey]} ${activitiesEnMessages[m.summaryKey]} ${activitiesEnMessages[m.infoKey]}`

    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'all', query: 'Bank Soal', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['quiz'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'resource', query: 'SLIDES', getSearchText: enSearch }).map(
        (m) => m.type,
      ),
      ['file'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'starred', query: 'tugas', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['assignment'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'resource', query: 'zip', getSearchText: enSearch }).map(
        (m) => m.type,
      ),
      ['folder', 'imscp'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'resource', query: 'paket konten', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['imscp'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'resource', query: 'sub-bab', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['book'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'resource', query: 'inline', getSearchText: enSearch }).map(
        (m) => m.type,
      ),
      ['text_media'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'pengumuman', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['forum'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'threaded', getSearchText: enSearch }).map(
        (m) => m.type,
      ),
      ['forum'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'kuota', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['choice'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'roll-call', getSearchText: enSearch }).map(
        (m) => m.type,
      ),
      ['attendance'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'survei', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['feedback'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'anonim', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['feedback', 'sticky_notes', 'workshop'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'dictionary', getSearchText: enSearch }).map(
        (m) => m.type,
      ),
      ['glossary'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'papan catatan', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['sticky_notes'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'version history', getSearchText: enSearch }).map(
        (m) => m.type,
      ),
      ['wiki'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'bercabang', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['lesson'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'branches', getSearchText: enSearch }).map(
        (m) => m.type,
      ),
      ['lesson'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'penilaian sejawat', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['workshop'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'peer review', getSearchText: enSearch }).map(
        (m) => m.type,
      ),
      ['workshop'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'basis data', getSearchText: idSearch }).map(
        (m) => m.type,
      ),
      ['database'],
    )
    assert.deepEqual(
      filterChooserModules(resolved, { tab: 'activity', query: 'structured entries', getSearchText: enSearch }).map(
        (m) => m.type,
      ),
      ['database'],
    )
  })
})

describe('applyOptimisticModuleStar & isActivityModuleKey', () => {
  it('updates target module star immutably without mutating original cache', () => {
    const list: ActivityModuleList = { items: [...SERVER_MODULES] }
    const starred = applyOptimisticModuleStar(list, 'quiz', true)

    assert.equal(list.items.find((m) => m.type === 'quiz')?.starred, false)
    assert.equal(starred.items.find((m) => m.type === 'quiz')?.starred, true)
    assert.equal(starred.items.find((m) => m.type === 'assignment')?.starred, true)

    const unstarred = applyOptimisticModuleStar(starred, 'assignment', false)
    assert.equal(unstarred.items.find((m) => m.type === 'assignment')?.starred, false)
    assert.equal(unstarred.items.find((m) => m.type === 'quiz')?.starred, true)
  })

  it('validates known module type keys', () => {
    assert.equal(isActivityModuleKey('assignment'), true)
    assert.equal(isActivityModuleKey('quiz'), true)
    assert.equal(isActivityModuleKey('file'), true)
    assert.equal(isActivityModuleKey('page'), true)
    assert.equal(isActivityModuleKey('url'), true)
    assert.equal(isActivityModuleKey('text_media'), true)
    assert.equal(isActivityModuleKey('folder'), true)
    assert.equal(isActivityModuleKey('book'), true)
    assert.equal(isActivityModuleKey('forum'), true)
    assert.equal(isActivityModuleKey('choice'), true)
    assert.equal(isActivityModuleKey('attendance'), true)
    assert.equal(isActivityModuleKey('feedback'), true)
    assert.equal(isActivityModuleKey('glossary'), true)
    assert.equal(isActivityModuleKey('sticky_notes'), true)
    assert.equal(isActivityModuleKey('wiki'), true)
    assert.equal(isActivityModuleKey('lesson'), true)
    assert.equal(isActivityModuleKey('workshop'), true)
    assert.equal(isActivityModuleKey('database'), true)
    assert.equal(isActivityModuleKey('imscp'), true)
    assert.equal(isActivityModuleKey('scorm'), true)
    assert.equal(isActivityModuleKey('h5p'), true)
    assert.equal(isActivityModuleKey('synthetic_unregistered'), false)
    assert.equal(isActivityModuleKey(null), false)
  })
})
