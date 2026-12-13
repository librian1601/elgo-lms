import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type ChoiceShowResults = Schemas['ChoiceShowResults']
export type ChoiceOptionInput = Schemas['ChoiceOptionInput']
export type ChoiceOptionUpsert = Schemas['ChoiceOptionUpsert']
export type ChoiceRespondent = Schemas['ChoiceRespondent']
export type ChoiceOption = Schemas['ChoiceOption']
export type Choice = Schemas['Choice']
export type CreateChoiceRequest = Schemas['CreateChoiceRequest']
export type UpdateChoiceRequest = Schemas['UpdateChoiceRequest']
export type SubmitChoiceResponseRequest = Schemas['SubmitChoiceResponseRequest']

/** Editable option row kept inside ActivityDraft while creating or editing a Choice. */
export interface ChoiceOptionDraft {
  /** Stable client-side key so React keeps input focus across reorders. */
  readonly key: string
  /** Server UUID when editing an existing option; absent for newly added rows. */
  readonly id?: string
  readonly label: string
  readonly maxAnswers: string
}
