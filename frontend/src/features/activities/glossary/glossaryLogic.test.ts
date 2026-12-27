import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  draftFromEntry,
  EMPTY_ENTRY_DRAFT,
  GLOSSARY_LETTERS,
  glossarySearchQuery,
  isGlossary,
  isGlossaryEntry,
  isGlossaryEntryPage,
  parseAliases,
  parseEntryDraft,
  parseLetter,
  parsePage,
} from './guards.ts'
import type { Glossary, GlossaryEntry } from './types.ts'

const CREATED = '2026-12-26T00:00:00Z'

const ENTRY: GlossaryEntry = {
  id: 'entry-1',
  activity_id: 'act-1',
  concept: 'Fotosintesis',
  definition_html: '<p>Proses pada tumbuhan.</p>',
  aliases: ['Asimilasi karbon', 'Photosynthesis'],
  status: 'pending',
  author: { id: 'u1', full_name: 'Sari' },
  can_edit: true,
  can_approve: false,
  created_at: CREATED,
  updated_at: CREATED,
}

const GLOSSARY: Glossary = {
  activity: {
    id: 'act-1',
    course_id: 'course-1',
    section_id: 'sec-1',
    kind: 'glossary',
    title: 'Istilah biologi',
    summary: '',
    position: 0,
    is_visible: true,
    created_at: CREATED,
    updated_at: CREATED,
  },
  require_approval: true,
  allow_student_entries: true,
  allow_duplicate_concepts: false,
  entry_count: 3,
  pending_count: 1,
  can_add_entry: true,
  can_manage: false,
}

describe('glossary runtime guards', () => {
  it('accepts valid payloads and refuses broken ones', () => {
    assert.equal(isGlossary(GLOSSARY), true)
    assert.equal(isGlossary({ ...GLOSSARY, pending_count: null }), false)
    assert.equal(isGlossaryEntry(ENTRY), true)
    assert.equal(isGlossaryEntry({ ...ENTRY, author: undefined }), true)
    assert.equal(isGlossaryEntry({ ...ENTRY, status: 'rejected' }), false)
    assert.equal(isGlossaryEntry({ ...ENTRY, aliases: [1] }), false)
    const page = { items: [ENTRY], total: 1, limit: 20, offset: 0 }
    assert.equal(isGlossaryEntryPage(page), true)
    assert.equal(isGlossaryEntryPage({ ...page, items: [{}] }), false)
  })
})

describe('glossary filters', () => {
  it('offers A to Z and #', () => {
    assert.equal(GLOSSARY_LETTERS.length, 27)
    assert.equal(GLOSSARY_LETTERS[0], 'A')
    assert.equal(GLOSSARY_LETTERS.at(-1), '#')
  })

  it('leaves blank filters out of the query and encodes the rest', () => {
    const all = { q: '  ', letter: null, status: null, limit: 20, offset: 0 }
    assert.equal(glossarySearchQuery(all), 'limit=20&offset=0')
    assert.equal(
      glossarySearchQuery({ ...all, q: ' sel & inti ', letter: '#', status: 'pending', offset: 20 }),
      'q=sel+%26+inti&letter=%23&status=pending&limit=20&offset=20',
    )
  })

  it('reads the letter and page of an address, whatever it holds', () => {
    assert.equal(parseLetter('b'), 'B')
    assert.equal(parseLetter('#'), '#')
    assert.equal(parseLetter('AB'), null)
    assert.equal(parseLetter(''), null)
    assert.equal(parseLetter(null), null)
    assert.equal(parsePage('3'), 3)
    assert.equal(parsePage('0'), 1)
    assert.equal(parsePage('-2'), 1)
    assert.equal(parsePage('x'), 1)
    assert.equal(parsePage(null), 1)
  })
})

describe('entry form', () => {
  it('reads one alias per line without blanks and repeats', () => {
    assert.deepEqual(parseAliases(' DNA \n\nAsam   deoksiribonukleat\r\ndna\n'), [
      'DNA',
      'Asam deoksiribonukleat',
    ])
    assert.deepEqual(parseAliases(''), [])
  })

  it('returns to the same input after a round trip', () => {
    assert.deepEqual(parseEntryDraft(draftFromEntry(ENTRY)), {
      ok: true,
      input: {
        concept: ENTRY.concept,
        definition_html: ENTRY.definition_html,
        aliases: ENTRY.aliases,
      },
    })
  })

  it('reports the first problem with the field it belongs to', () => {
    const draft = draftFromEntry(ENTRY)
    assert.deepEqual(parseEntryDraft(EMPTY_ENTRY_DRAFT), {
      ok: false,
      problem: { kind: 'concept_required', field: 'concept' },
    })
    assert.deepEqual(parseEntryDraft({ ...draft, definitionHtml: '<p>&nbsp;</p>' }), {
      ok: false,
      problem: { kind: 'definition_required', field: 'definition_html' },
    })
    const many = Array.from({ length: 21 }, (_, i) => `alias ${i}`).join('\n')
    assert.deepEqual(parseEntryDraft({ ...draft, aliases: many }), {
      ok: false,
      problem: { kind: 'too_many_aliases', field: 'aliases' },
    })
    assert.deepEqual(parseEntryDraft({ ...draft, aliases: 'a'.repeat(101) }), {
      ok: false,
      problem: { kind: 'alias_too_long', field: 'aliases' },
    })
  })
})
