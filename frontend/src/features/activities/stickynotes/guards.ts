import type {
  StickyNote,
  StickyNoteColumn,
  StickyNoteColumnList,
  StickyNoteColumnTone,
  StickyNotesBoard,
  StickyNoteVoteResult,
} from './types.ts'

export const STICKY_NOTE_TONES: readonly StickyNoteColumnTone[] = [
  'neutral',
  'accent',
  'info',
  'success',
  'warning',
]

export const MAX_COLUMNS = 20
export const MAX_COLUMN_TITLE = 120
export const MAX_NOTE_BODY = 1000
export const MAX_NOTES_PER_USER = 200

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

const isString = (value: unknown): value is string => typeof value === 'string'

export function isStickyNoteTone(value: unknown): value is StickyNoteColumnTone {
  return (
    value === 'neutral' ||
    value === 'accent' ||
    value === 'info' ||
    value === 'success' ||
    value === 'warning'
  )
}

export function isStickyNote(value: unknown): value is StickyNote {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['activity_id']) &&
    isString(value['column_id']) &&
    isString(value['body']) &&
    typeof value['position'] === 'number' &&
    typeof value['vote_count'] === 'number' &&
    typeof value['my_voted'] === 'boolean' &&
    typeof value['is_mine'] === 'boolean' &&
    typeof value['can_edit'] === 'boolean' &&
    typeof value['can_delete'] === 'boolean' &&
    typeof value['can_move'] === 'boolean' &&
    (value['author'] === undefined ||
      (isRecord(value['author']) &&
        isString(value['author']['id']) &&
        isString(value['author']['full_name'])))
  )
}

export function isStickyNoteColumn(value: unknown): value is StickyNoteColumn {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['activity_id']) &&
    isString(value['title']) &&
    typeof value['position'] === 'number' &&
    isStickyNoteTone(value['tone']) &&
    Array.isArray(value['notes']) &&
    value['notes'].every(isStickyNote)
  )
}

export function isStickyNoteColumnList(value: unknown): value is StickyNoteColumnList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isStickyNoteColumn)
  )
}

export function isStickyNotesBoard(value: unknown): value is StickyNotesBoard {
  return (
    isRecord(value) &&
    isRecord(value['activity']) &&
    isString(value['activity']['id']) &&
    typeof value['allow_votes'] === 'boolean' &&
    typeof value['anonymous_authors'] === 'boolean' &&
    (value['max_notes_per_user'] === undefined ||
      value['max_notes_per_user'] === null ||
      typeof value['max_notes_per_user'] === 'number') &&
    typeof value['locked'] === 'boolean' &&
    typeof value['my_note_count'] === 'number' &&
    typeof value['can_add_note'] === 'boolean' &&
    typeof value['can_vote'] === 'boolean' &&
    typeof value['can_manage'] === 'boolean' &&
    Array.isArray(value['columns']) &&
    value['columns'].every(isStickyNoteColumn)
  )
}

export function isStickyNoteVoteResult(value: unknown): value is StickyNoteVoteResult {
  return (
    isRecord(value) &&
    isString(value['note_id']) &&
    typeof value['voted'] === 'boolean' &&
    typeof value['vote_count'] === 'number'
  )
}

export type MaxNotesParseResult =
  | { readonly ok: true; readonly value: number | null }
  | { readonly ok: false }

/** Parses the optional integer quota input (`""` means unlimited / null). */
export function parseMaxNotesInput(raw: string): MaxNotesParseResult {
  const trimmed = raw.trim()
  if (trimmed === '') {
    return { ok: true, value: null }
  }
  if (!/^\d+$/.test(trimmed)) {
    return { ok: false }
  }
  const parsed = Number.parseInt(trimmed, 10)
  if (!Number.isSafeInteger(parsed) || parsed < 1 || parsed > MAX_NOTES_PER_USER) {
    return { ok: false }
  }
  return { ok: true, value: parsed }
}

export type ColumnTitleProblem = 'required' | 'too_long' | null

export function validateColumnTitle(raw: string): ColumnTitleProblem {
  const normalized = raw.trim().replace(/\s+/g, ' ')
  if (normalized === '') {
    return 'required'
  }
  if ([...normalized].length > MAX_COLUMN_TITLE) {
    return 'too_long'
  }
  return null
}

export type NoteBodyProblem = 'required' | 'too_long' | null

export function validateNoteBody(raw: string): NoteBodyProblem {
  const normalized = raw.replace(/\r\n/g, '\n').replace(/\r/g, '\n').trim()
  if (normalized === '') {
    return 'required'
  }
  if ([...normalized].length > MAX_NOTE_BODY) {
    return 'too_long'
  }
  return null
}

/** Swaps one column left (-1) or right (+1) and returns the new ordered list. */
export function moveColumnInOrder(
  columns: readonly StickyNoteColumn[],
  index: number,
  offset: -1 | 1,
): readonly StickyNoteColumn[] | null {
  const target = index + offset
  if (index < 0 || index >= columns.length || target < 0 || target >= columns.length) {
    return null
  }
  const next = [...columns]
  const current = next[index]
  const neighbor = next[target]
  if (current === undefined || neighbor === undefined) {
    return null
  }
  next[index] = neighbor
  next[target] = current
  return next.map((col, pos) => ({ ...col, position: pos }))
}

export type NoteAuthorDisplay =
  | { readonly kind: 'named'; readonly name: string }
  | { readonly kind: 'self_anonymous' }
  | { readonly kind: 'anonymous' }
  | { readonly kind: 'gone' }

/** Resolves how a note's author should be displayed respecting anonymous mode. */
export function resolveNoteAuthorDisplay(
  note: Pick<StickyNote, 'author' | 'is_mine'>,
  anonymousAuthors: boolean,
  canManage: boolean,
): NoteAuthorDisplay {
  if (anonymousAuthors && !canManage) {
    return note.is_mine ? { kind: 'self_anonymous' } : { kind: 'anonymous' }
  }
  if (note.author !== undefined) {
    return { kind: 'named', name: note.author.full_name }
  }
  return { kind: 'gone' }
}

/** Optimistically flips a note's vote count and voted state inside a board snapshot. */
export function applyOptimisticNoteVote(
  board: StickyNotesBoard,
  noteId: string,
): StickyNotesBoard {
  return {
    ...board,
    columns: board.columns.map((col) => ({
      ...col,
      notes: col.notes.map((note) => {
        if (note.id !== noteId) {
          return note
        }
        const nextVoted = !note.my_voted
        return {
          ...note,
          my_voted: nextVoted,
          vote_count: Math.max(0, note.vote_count + (nextVoted ? 1 : -1)),
        }
      }),
    })),
  }
}
