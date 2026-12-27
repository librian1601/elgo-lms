import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { ApiError } from '../../../api/types.ts'
import { activitiesEnMessages } from '../../../core/i18n/locales/activities.en.ts'
import { activitiesIdMessages } from '../../../core/i18n/locales/activities.id.ts'
import { isImscpDetail, isPackageLaunch } from './guards.ts'
import {
  checkPackageFile,
  countVisited,
  describePackageProblem,
  flattenToc,
  packagePageUrl,
  renewDelay,
  resolvePage,
  selectLaunch,
  tocPages,
} from './imscpLogic.ts'
import { explainPackageError } from './packageError.ts'
import type { PackageLaunch, PackageTocItem } from './types.ts'

const TOC: readonly PackageTocItem[] = [
  { id: 'intro', title: 'Pendahuluan', href: 'intro.html', items: [] },
  {
    id: 'unit-1',
    title: 'Unit 1',
    href: null,
    items: [
      {
        id: 'unit-1a',
        title: 'Pecahan',
        href: 'unit1/a.html?mode=baca#awal',
        items: [{ id: 'unit-1a-i', title: 'Latihan', href: 'unit1/a%20i.html', items: [] }],
      },
    ],
  },
  { id: 'end', title: 'Penutup', href: 'end.html', items: [] },
]
const ROWS = flattenToc(TOC)
const PAGES = tocPages(ROWS)

const NOW = Date.parse('2026-12-27T08:00:00Z')
const MINUTE = 60_000

function launch(token: string, minutesLeft: number, revision = 'r1'): PackageLaunch {
  return {
    token,
    base_path: `/pkg/${token}/`,
    revision_id: revision,
    expires_at: new Date(NOW + minutesLeft * MINUTE).toISOString(),
  }
}

describe('table of contents', () => {
  it('flattens every level in reading order', () => {
    assert.deepEqual(
      ROWS.map((row) => [row.id, row.depth]),
      [
        ['intro', 0],
        ['unit-1', 0],
        ['unit-1a', 1],
        ['unit-1a-i', 2],
        ['end', 0],
      ],
    )
  })

  it('steps over headings, which open no page', () => {
    assert.deepEqual(
      PAGES.map((page) => page.id),
      ['intro', 'unit-1a', 'unit-1a-i', 'end'],
    )
    const position = resolvePage(PAGES, 'unit-1a')
    assert.equal(position?.previous?.id, 'intro')
    assert.equal(position?.next?.id, 'unit-1a-i')
  })

  it('has no page before the first or after the last', () => {
    assert.equal(resolvePage(PAGES, 'intro')?.previous, null)
    assert.equal(resolvePage(PAGES, 'end')?.next, null)
  })

  it('opens the chosen page, else the last one read, else the first', () => {
    assert.equal(resolvePage(PAGES, 'end', 'unit-1a')?.current.id, 'end')
    assert.equal(resolvePage(PAGES, null, 'unit-1a')?.current.id, 'unit-1a')
    assert.equal(resolvePage(PAGES, null, null)?.current.id, 'intro')
    // A heading or an item of a replaced package cannot be opened.
    assert.equal(resolvePage(PAGES, 'unit-1', 'gone')?.current.id, 'intro')
    assert.equal(resolvePage([], null), null)
  })

  it('counts only pages that still exist', () => {
    assert.equal(countVisited(PAGES, []), 0)
    assert.equal(countVisited(PAGES, ['intro', 'end', 'end', 'gone', 'unit-1']), 2)
  })
})

describe('launch tokens', () => {
  it('keeps the escaped address, query and fragment of a page', () => {
    assert.equal(
      packagePageUrl('http://localhost:8080', launch('abc', 120), 'unit1/a.html?mode=baca#awal'),
      'http://localhost:8080/pkg/abc/unit1/a.html?mode=baca#awal',
    )
    assert.equal(packagePageUrl('', launch('abc', 120), 'unit1/a%20i.html'), '/pkg/abc/unit1/a%20i.html')
  })

  it('renews before the end, and never in a tight loop', () => {
    assert.equal(renewDelay(launch('a', 120).expires_at, NOW), 115 * MINUTE)
    assert.equal(renewDelay(launch('a', 3).expires_at, NOW), MINUTE)
    assert.equal(renewDelay(launch('a', -30).expires_at, NOW), MINUTE)
    assert.equal(renewDelay('kapan-kapan', NOW), MINUTE)
  })

  it('does not reload the page being read when a new token arrives', () => {
    const inUse = launch('lama', 5)
    assert.equal(selectLaunch(inUse, launch('baru', 120), NOW), inUse)
  })

  it('moves on when the token ends or the package was replaced', () => {
    const latest = launch('baru', 120)
    assert.equal(selectLaunch(null, latest, NOW), latest)
    assert.equal(selectLaunch(launch('lama', 0.5), latest, NOW), latest)
    assert.equal(selectLaunch(launch('lama', 60, 'r0'), latest, NOW), latest)
  })
})

describe('package file check', () => {
  const file = (name: string, size = 10) => ({ name, size })

  it('accepts a .zip file up to the limit', () => {
    assert.equal(checkPackageFile(file('materi.zip', 100), 100), null)
    assert.equal(checkPackageFile(file('MATERI.ZIP'), 100), null)
  })

  it('names what is wrong', () => {
    assert.equal(checkPackageFile(null, 100), 'missing')
    assert.equal(checkPackageFile(file('materi.rar'), 100), 'wrong_type')
    assert.equal(checkPackageFile(file('materi.zip.html'), 100), 'wrong_type')
    assert.equal(checkPackageFile(file('zip'), 100), 'wrong_type')
    assert.equal(checkPackageFile(file('materi.zip', 0), 100), 'empty')
    assert.equal(checkPackageFile(file('materi.zip', 101), 100), 'too_large')
  })
})

describe('refused packages', () => {
  const refused = (code: string, reason: string) =>
    new ApiError(400, code, 'the package was rejected', { file: reason })

  it('names the file at fault', () => {
    assert.deepEqual(
      describePackageProblem(refused('package_forbidden_file', 'contains a file type that is not allowed: a: b.php')),
      { key: 'activity.package.errForbiddenFile', subject: 'a: b.php' },
    )
    assert.deepEqual(describePackageProblem(refused('package_no_entry', 'contains no page to open')), {
      key: 'activity.package.errNoEntry',
      subject: null,
    })
  })

  it('leaves other errors alone', () => {
    const other = new ApiError(403, 'forbidden', 'no')
    const t = () => 'pesan'
    assert.equal(describePackageProblem(other), null)
    assert.equal(describePackageProblem(refused('constructor', 'x')), null)
    assert.equal(explainPackageError(other, t), other)
  })

  it('puts the message at the file field', () => {
    const shown = explainPackageError(refused('package_unsafe_entry', 'contains a symbolic link: x'), () => 'Ditolak.')
    assert.ok(shown instanceof ApiError)
    assert.deepEqual(shown.details, { file: 'Ditolak. (x)' })
  })
})

describe('payload guards', () => {
  const detail = {
    activity: {
      id: 'a1',
      course_id: 'c1',
      section_id: 's1',
      kind: 'imscp',
      title: 'Pecahan',
      summary: '',
      position: 0,
      is_visible: true,
    },
    package: {
      revision_id: 'r1',
      filename: 'pecahan.zip',
      size: 10,
      file_count: 4,
      total_extracted_bytes: 40,
      page_count: 4,
      manifest_title: 'Pecahan',
      default_entry_path: 'intro.html',
      uploaded_at: '2026-12-27T08:00:00Z',
    },
    toc: TOC,
    progress: { revision_id: 'r1', last_item_id: null, visited_item_ids: [], completed: false },
    can_manage: false,
    max_upload_bytes: 100,
  }

  it('accepts a package and checks the contents of every level', () => {
    assert.equal(isImscpDetail(detail), true)
    const broken = [{ id: 'x', title: 'X', href: null, items: [{ id: 'y', title: 'Y', items: [] }] }]
    assert.equal(isImscpDetail({ ...detail, toc: broken }), false)
  })

  it('frames nothing but the package route', () => {
    assert.equal(isPackageLaunch(launch('abc', 120)), true)
    assert.equal(isPackageLaunch({ ...launch('abc', 120), base_path: '//evil.example/' }), false)
  })
})

describe('dictionaries', () => {
  it('has the same package keys in both languages', () => {
    const keys = (messages: object) =>
      Object.keys(messages)
        .filter((key) => /imscp|activity\.package\./i.test(key))
        .toSorted()
    assert.ok(keys(activitiesIdMessages).length > 40)
    assert.deepEqual(keys(activitiesEnMessages), keys(activitiesIdMessages))
  })
})
