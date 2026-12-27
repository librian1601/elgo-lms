import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  applyOptimisticNoteVote,
  isStickyNote,
  isStickyNoteColumn,
  isStickyNoteColumnList,
  isStickyNotesBoard,
  isStickyNoteVoteResult,
  MAX_COLUMN_TITLE,
  MAX_NOTE_BODY,
  moveColumnInOrder,
  parseMaxNotesInput,
  resolveNoteAuthorDisplay,
  validateColumnTitle,
  validateNoteBody,
} from './guards.ts'
import type { StickyNote, StickyNoteColumn, StickyNotesBoard } from './types.ts'

const SAMPLE_NOTE: StickyNote = {
  id: 'note-1',
  activity_id: 'act-1',
  column_id: 'col-1',
  body: 'Diskusi sangat membantu',
  position: 0,
  author: { id: 'u-1', full_name: 'Siti Rahma' },
  vote_count: 2,
  my_voted: false,
  is_mine: true,
  can_edit: true,
  can_delete: true,
  can_move: true,
  created_at: '2026-12-27T00:00:00Z',
  updated_at: '2026-12-27T00:00:00Z',
}

const SAMPLE_COL_1: StickyNoteColumn = {
  id: 'col-1',
  activity_id: 'act-1',
  title: 'Hal Baik',
  position: 0,
  tone: 'success',
  notes: [SAMPLE_NOTE],
  created_at: '2026-12-27T00:00:00Z',
  updated_at: '2026-12-27T00:00:00Z',
}

const SAMPLE_COL_2: StickyNoteColumn = {
  id: 'col-2',
  activity_id: 'act-1',
  title: 'Perbaikan',
  position: 1,
  tone: 'warning',
  notes: [],
  created_at: '2026-12-27T00:00:00Z',
  updated_at: '2026-12-27T00:00:00Z',
}

const SAMPLE_BOARD: StickyNotesBoard = {
  activity: {
    id: 'act-1',
    course_id: 'course-1',
    section_id: 'sec-1',
    kind: 'sticky_notes',
    title: 'Retrospektif',
    summary: '',
    position: 0,
    is_visible: true,
    created_at: '2026-12-27T00:00:00Z',
    updated_at: '2026-12-27T00:00:00Z',
  },
  allow_votes: true,
  anonymous_authors: false,
  max_notes_per_user: 3,
  locked: false,
  my_note_count: 1,
  can_add_note: true,
  can_vote: true,
  can_manage: false,
  columns: [SAMPLE_COL_1, SAMPLE_COL_2],
}

describe('sticky notes runtime type guards', () => {
  it('validates board, column, note, and vote result shapes', () => {
    assert.equal(isStickyNote(SAMPLE_NOTE), true)
    assert.equal(isStickyNote({ ...SAMPLE_NOTE, author: undefined }), true)
    assert.equal(isStickyNote({ ...SAMPLE_NOTE, vote_count: '2' }), false)

    assert.equal(isStickyNoteColumn(SAMPLE_COL_1), true)
    assert.equal(isStickyNoteColumn({ ...SAMPLE_COL_1, tone: 'rainbow' }), false)
    assert.equal(isStickyNoteColumnList({ items: [SAMPLE_COL_1, SAMPLE_COL_2] }), true)

    assert.equal(isStickyNotesBoard(SAMPLE_BOARD), true)
    assert.equal(isStickyNotesBoard({ ...SAMPLE_BOARD, max_notes_per_user: null }), true)
    assert.equal(isStickyNotesBoard({ ...SAMPLE_BOARD, columns: 'bad' }), false)

    assert.equal(
      isStickyNoteVoteResult({ note_id: 'note-1', voted: true, vote_count: 3 }),
      true,
    )
    assert.equal(isStickyNoteVoteResult({ note_id: 'note-1', voted: 'yes', vote_count: 3 }), false)
  })
})

describe('sticky notes validation and quota helpers', () => {
  it('parses optional max_notes_per_user values cleanly', () => {
    assert.deepEqual(parseMaxNotesInput(''), { ok: true, value: null })
    assert.deepEqual(parseMaxNotesInput('   '), { ok: true, value: null })
    assert.deepEqual(parseMaxNotesInput('1'), { ok: true, value: 1 })
    assert.deepEqual(parseMaxNotesInput('200'), { ok: true, value: 200 })
    assert.equal(parseMaxNotesInput('0').ok, false)
    assert.equal(parseMaxNotesInput('-5').ok, false)
    assert.equal(parseMaxNotesInput('201').ok, false)
    assert.equal(parseMaxNotesInput('3.5').ok, false)
    assert.equal(parseMaxNotesInput('abc').ok, false)
  })

  it('validates column titles and note bodies', () => {
    assert.equal(validateColumnTitle('   '), 'required')
    assert.equal(validateColumnTitle('A'.repeat(MAX_COLUMN_TITLE + 1)), 'too_long')
    assert.equal(validateColumnTitle('Ide Utama'), null)

    assert.equal(validateNoteBody(' \n\t '), 'required')
    assert.equal(validateNoteBody('X'.repeat(MAX_NOTE_BODY + 1)), 'too_long')
    assert.equal(validateNoteBody('Catatan\nbaris dua'), null)
  })
})

describe('sticky notes board interactions', () => {
  it('reorders columns safely and rejects out-of-bounds moves', () => {
    assert.equal(moveColumnInOrder([SAMPLE_COL_1, SAMPLE_COL_2], 0, -1), null)
    assert.equal(moveColumnInOrder([SAMPLE_COL_1, SAMPLE_COL_2], 1, 1), null)

    const moved = moveColumnInOrder([SAMPLE_COL_1, SAMPLE_COL_2], 0, 1)
    assert.ok(moved !== null)
    assert.deepEqual(
      moved.map((c) => [c.id, c.position]),
      [
        ['col-2', 0],
        ['col-1', 1],
      ],
    )
  })

  it('resolves author labels respecting anonymous_authors and manager visibility', () => {
    assert.deepEqual(resolveNoteAuthorDisplay(SAMPLE_NOTE, false, false), {
      kind: 'named',
      name: 'Siti Rahma',
    })
    assert.deepEqual(resolveNoteAuthorDisplay(SAMPLE_NOTE, true, false), {
      kind: 'self_anonymous',
    })
    assert.deepEqual(
      resolveNoteAuthorDisplay({ author: undefined, is_mine: false }, true, false),
      { kind: 'anonymous' },
    )
    assert.deepEqual(resolveNoteAuthorDisplay(SAMPLE_NOTE, true, true), {
      kind: 'named',
      name: 'Siti Rahma',
    })
    assert.deepEqual(resolveNoteAuthorDisplay({ author: undefined, is_mine: false }, false, true), {
      kind: 'gone',
    })
  })

  it('toggles note vote optimistically without mutating original snapshot', () => {
    const upvoted = applyOptimisticNoteVote(SAMPLE_BOARD, 'note-1')
    assert.equal(SAMPLE_BOARD.columns[0]?.notes[0]?.my_voted, false)
    assert.equal(SAMPLE_BOARD.columns[0]?.notes[0]?.vote_count, 2)
    assert.equal(upvoted.columns[0]?.notes[0]?.my_voted, true)
    assert.equal(upvoted.columns[0]?.notes[0]?.vote_count, 3)

    const unvoted = applyOptimisticNoteVote(upvoted, 'note-1')
    assert.equal(unvoted.columns[0]?.notes[0]?.my_voted, false)
    assert.equal(unvoted.columns[0]?.notes[0]?.vote_count, 2)
  })
})
