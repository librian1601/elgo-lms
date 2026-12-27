import { isRichHtmlBlank } from '../forum/threadTree.ts'
import type {
  Glossary,
  GlossaryEntry,
  GlossaryEntryDraft,
  GlossaryEntryInput,
  GlossaryEntryPage,
  GlossaryEntryStatus,
  GlossarySearch,
} from './types.ts'

export const GLOSSARY_LETTERS: readonly string[] = [...'ABCDEFGHIJKLMNOPQRSTUVWXYZ', '#']

export const MAX_CONCEPT_LENGTH = 200
export const MAX_ALIASES = 20
export const MAX_ALIAS_LENGTH = 100
export const MAX_SEARCH_LENGTH = 200

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

const isString = (value: unknown): value is string => typeof value === 'string'

function isEntryStatus(value: unknown): value is GlossaryEntryStatus {
  return value === 'approved' || value === 'pending'
}

export function isGlossary(value: unknown): value is Glossary {
  return (
    isRecord(value) &&
    isRecord(value['activity']) &&
    isString(value['activity']['id']) &&
    typeof value['require_approval'] === 'boolean' &&
    typeof value['allow_student_entries'] === 'boolean' &&
    typeof value['allow_duplicate_concepts'] === 'boolean' &&
    typeof value['entry_count'] === 'number' &&
    typeof value['pending_count'] === 'number' &&
    typeof value['can_add_entry'] === 'boolean' &&
    typeof value['can_manage'] === 'boolean'
  )
}

export function isGlossaryEntry(value: unknown): value is GlossaryEntry {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['activity_id']) &&
    isString(value['concept']) &&
    isString(value['definition_html']) &&
    Array.isArray(value['aliases']) &&
    value['aliases'].every(isString) &&
    isEntryStatus(value['status']) &&
    (value['author'] === undefined ||
      (isRecord(value['author']) &&
        isString(value['author']['id']) &&
        isString(value['author']['full_name']))) &&
    typeof value['can_edit'] === 'boolean' &&
    typeof value['can_approve'] === 'boolean'
  )
}

export function isGlossaryEntryPage(value: unknown): value is GlossaryEntryPage {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isGlossaryEntry) &&
    typeof value['total'] === 'number' &&
    typeof value['limit'] === 'number' &&
    typeof value['offset'] === 'number'
  )
}

/** The query string of a search; blank filters are left out. */
export function glossarySearchQuery(search: GlossarySearch): string {
  const params = new URLSearchParams()
  const q = search.q.trim()
  if (q !== '') {
    params.set('q', q)
  }
  if (search.letter !== null) {
    params.set('letter', search.letter)
  }
  if (search.status !== null) {
    params.set('status', search.status)
  }
  params.set('limit', String(search.limit))
  params.set('offset', String(search.offset))
  return params.toString()
}

/** Reads a letter filter from the address; anything unknown means all. */
export function parseLetter(raw: string | null): string | null {
  const letter = (raw ?? '').toUpperCase()
  return GLOSSARY_LETTERS.includes(letter) ? letter : null
}

/** Reads a page number from the address, 1 when it is missing or broken. */
export function parsePage(raw: string | null): number {
  const page = raw !== null && /^\d{1,6}$/.test(raw) ? Number.parseInt(raw, 10) : 1
  return Math.max(1, page)
}

/** One alias per line; blank and repeated ones are dropped, as on the server. */
export function parseAliases(text: string): readonly string[] {
  const seen = new Set<string>()
  const aliases: string[] = []
  for (const line of text.split('\n')) {
    const alias = line.trim().replace(/\s+/g, ' ')
    const key = alias.toLocaleLowerCase()
    if (alias !== '' && !seen.has(key)) {
      seen.add(key)
      aliases.push(alias)
    }
  }
  return aliases
}

export const EMPTY_ENTRY_DRAFT: GlossaryEntryDraft = Object.freeze({
  concept: '',
  definitionHtml: '',
  aliases: '',
})

export function draftFromEntry(entry: GlossaryEntry): GlossaryEntryDraft {
  return {
    concept: entry.concept,
    definitionHtml: entry.definition_html,
    aliases: entry.aliases.join('\n'),
  }
}

export type EntryDraftProblem =
  | { readonly kind: 'concept_required'; readonly field: 'concept' }
  | { readonly kind: 'definition_required'; readonly field: 'definition_html' }
  | { readonly kind: 'too_many_aliases'; readonly field: 'aliases' }
  | { readonly kind: 'alias_too_long'; readonly field: 'aliases' }

export function parseEntryDraft(
  draft: GlossaryEntryDraft,
):
  | { readonly ok: true; readonly input: GlossaryEntryInput }
  | { readonly ok: false; readonly problem: EntryDraftProblem } {
  const concept = draft.concept.trim()
  if (concept === '') {
    return { ok: false, problem: { kind: 'concept_required', field: 'concept' } }
  }
  if (isRichHtmlBlank(draft.definitionHtml)) {
    return { ok: false, problem: { kind: 'definition_required', field: 'definition_html' } }
  }
  const aliases = parseAliases(draft.aliases)
  if (aliases.length > MAX_ALIASES) {
    return { ok: false, problem: { kind: 'too_many_aliases', field: 'aliases' } }
  }
  if (aliases.some((alias) => [...alias].length > MAX_ALIAS_LENGTH)) {
    return { ok: false, problem: { kind: 'alias_too_long', field: 'aliases' } }
  }
  return {
    ok: true,
    input: { concept, definition_html: draft.definitionHtml, aliases: [...aliases] },
  }
}
