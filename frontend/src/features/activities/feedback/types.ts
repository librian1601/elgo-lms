import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type Feedback = Schemas['Feedback']
export type FeedbackQuestionKind = Schemas['FeedbackQuestionKind']
export type FeedbackQuestion = Schemas['FeedbackQuestion']
export type FeedbackQuestionList = Schemas['FeedbackQuestionList']
export type FeedbackQuestionInput = Schemas['FeedbackQuestionInput']
export type FeedbackAnswer = Schemas['FeedbackAnswer']
export type FeedbackSubmission = Schemas['FeedbackSubmission']
export type FeedbackSubmissionPage = Schemas['FeedbackSubmissionPage']
export type FeedbackQuestionSummary = Schemas['FeedbackQuestionSummary']
export type FeedbackSummary = Schemas['FeedbackSummary']
export type CreateFeedbackRequest = Schemas['CreateFeedbackRequest']
export type UpdateFeedbackRequest = Schemas['UpdateFeedbackRequest']
export type SubmitFeedbackRequest = Schemas['SubmitFeedbackRequest']

/** What a participant has filled in for one question; absent parts are blank. */
export interface FeedbackAnswerDraft {
  readonly optionIds?: readonly string[]
  readonly rating?: number
  readonly text?: string
}

/** Answers by question id. */
export type FeedbackAnswersDraft = Readonly<Record<string, FeedbackAnswerDraft>>

/** Editable option row of the question form. */
export interface FeedbackOptionDraft {
  /** Stable client-side key so React keeps input focus across reorders. */
  readonly key: string
  /** Server UUID of an existing option; absent for newly added rows. */
  readonly id?: string
  readonly label: string
}

/** What the question form holds, for every kind. */
export interface FeedbackQuestionDraft {
  readonly kind: FeedbackQuestionKind
  readonly prompt: string
  readonly required: boolean
  readonly options: readonly FeedbackOptionDraft[]
  readonly ratingMax: string
}
