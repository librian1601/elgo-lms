import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type Lesson = Schemas['Lesson']
export type LessonGradingMethod = Schemas['LessonGradingMethod']
export type LessonQuestionType = Schemas['LessonQuestionType']
export type LessonJumpType = Schemas['LessonJumpType']
export type LessonAttempt = Schemas['LessonAttempt']
export type LessonBranch = Schemas['LessonBranch']
export type LessonBranchInput = Schemas['LessonBranchInput']
export type LessonPage = Schemas['LessonPage']
export type LessonPageInput = Schemas['LessonPageInput']
export type LessonPageList = Schemas['LessonPageList']
export type LessonPlayPage = Schemas['LessonPlayPage']
export type LessonPlayState = Schemas['LessonPlayState']
export type LessonStepInput = Schemas['LessonStepInput']
export type LessonStepResult = Schemas['LessonStepResult']
export type LessonReviewPage = Schemas['LessonReviewPage']
export type LessonAttemptStep = Schemas['LessonAttemptStep']
export type LessonAttemptDetail = Schemas['LessonAttemptDetail']
export type LessonAttemptRow = Schemas['LessonAttemptRow']
export type LessonAttemptPage = Schemas['LessonAttemptPage']
export type CreateLessonRequest = Schemas['CreateLessonRequest']
export type UpdateLessonRequest = Schemas['UpdateLessonRequest']

/** What teachers pick when they add a page: material, or one type of question. */
export type LessonPageType = 'content' | LessonQuestionType

/** One button or answer of the page form. */
export interface LessonBranchDraft {
  /** Stable client-side key so React keeps input focus across reorders. */
  readonly key: string
  /** Server UUID of an existing branch; absent for newly added rows. */
  readonly id?: string
  readonly label: string
  /** The accepted answer of a short_text question. */
  readonly answerText: string
  /** Of a short_text question: takes every answer that no other branch does. */
  readonly anyOther: boolean
  readonly responseHtml: string
  readonly isCorrect: boolean
  /** Kept as typed. */
  readonly score: string
  readonly jumpType: LessonJumpType
  /** Only used by the jump to a specific page. */
  readonly jumpTargetId: string
}

export interface LessonPageDraft {
  readonly type: LessonPageType
  readonly title: string
  readonly bodyHtml: string
  readonly branches: readonly LessonBranchDraft[]
}

/** The words a new true/false question starts with. */
export interface TrueFalseLabels {
  readonly true: string
  readonly false: string
}
