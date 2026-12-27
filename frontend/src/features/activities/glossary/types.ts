import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type Glossary = Schemas['Glossary']
export type GlossaryEntryStatus = Schemas['GlossaryEntryStatus']
export type GlossaryEntry = Schemas['GlossaryEntry']
export type GlossaryEntryPage = Schemas['GlossaryEntryPage']
export type GlossaryEntryInput = Schemas['GlossaryEntryInput']
export type CreateGlossaryRequest = Schemas['CreateGlossaryRequest']
export type UpdateGlossaryRequest = Schemas['UpdateGlossaryRequest']

export interface GlossarySearch {
  readonly q: string
  /** A letter from A to Z, `#` for every other start, or null for all. */
  readonly letter: string | null
  readonly status: GlossaryEntryStatus | null
  readonly limit: number
  readonly offset: number
}

/** What the entry form holds. Aliases are written one per line. */
export interface GlossaryEntryDraft {
  readonly concept: string
  readonly definitionHtml: string
  readonly aliases: string
}
