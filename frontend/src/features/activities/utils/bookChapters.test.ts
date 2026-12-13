import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { BookChapter } from '../types.ts'
import {
  filterVisibleChapters,
  numberBookChapters,
  resolveActiveChapter,
} from './bookChapters.ts'

function chapter(
  id: string,
  position: number,
  options: { readonly isSubchapter?: boolean; readonly hidden?: boolean } = {},
): BookChapter {
  return {
    id,
    activity_id: 'book-1',
    title: `Title ${id}`,
    content_html: `<p>${id}</p>`,
    is_subchapter: options.isSubchapter ?? false,
    position,
    hidden: options.hidden ?? false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
}

describe('filterVisibleChapters & numberBookChapters', () => {
  const sample: readonly BookChapter[] = [
    chapter('c3', 2, { isSubchapter: true }),
    chapter('c1', 0),
    chapter('c2', 1, { isSubchapter: true, hidden: true }),
    chapter('c4', 3),
  ]

  it('orders by position and filters hidden chapters when includeHidden is false', () => {
    const readerView = filterVisibleChapters(sample, false)
    assert.deepEqual(
      readerView.map((c) => c.id),
      ['c1', 'c3', 'c4'],
    )

    const editView = filterVisibleChapters(sample, true)
    assert.deepEqual(
      editView.map((c) => c.id),
      ['c1', 'c2', 'c3', 'c4'],
    )
  })

  it('numbers chapters and subchapters cleanly across two levels', () => {
    const editEntries = numberBookChapters(filterVisibleChapters(sample, true))
    assert.deepEqual(
      editEntries.map((e) => `${e.chapter.id}:${e.number}`),
      ['c1:1', 'c2:1.1', 'c3:1.2', 'c4:2'],
    )

    // Leading subchapter before any main chapter still numbers deterministically.
    const leadingSub = numberBookChapters([chapter('s1', 0, { isSubchapter: true }), chapter('m1', 1)])
    assert.deepEqual(
      leadingSub.map((e) => e.number),
      ['0.1', '1'],
    )
  })
})

describe('resolveActiveChapter', () => {
  const entries = numberBookChapters([
    chapter('a', 0),
    chapter('b', 1, { isSubchapter: true }),
    chapter('c', 2),
  ])

  it('selects the requested chapter and computes prev/next links', () => {
    const mid = resolveActiveChapter(entries, 'b')
    assert.equal(mid.active?.chapter.id, 'b')
    assert.equal(mid.prev?.chapter.id, 'a')
    assert.equal(mid.next?.chapter.id, 'c')
    assert.equal(mid.activeIndex, 1)

    const first = resolveActiveChapter(entries, 'a')
    assert.equal(first.prev, null)
    assert.equal(first.next?.chapter.id, 'b')

    const last = resolveActiveChapter(entries, 'c')
    assert.equal(last.prev?.chapter.id, 'b')
    assert.equal(last.next, null)
  })

  it('falls back to the first chapter when requested id is absent or unknown', () => {
    assert.equal(resolveActiveChapter(entries, null).active?.chapter.id, 'a')
    assert.equal(resolveActiveChapter(entries, 'missing').active?.chapter.id, 'a')
    assert.equal(resolveActiveChapter([], 'a').active, null)
  })
})
