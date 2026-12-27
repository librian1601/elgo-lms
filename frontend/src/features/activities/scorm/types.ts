import type { components } from '../../../api/generated/schema.d.ts'

export type ScormDetail = components['schemas']['ScormDetail']
export type ScormPackage = components['schemas']['ScormPackage']
export type ScormItem = components['schemas']['ScormItem']
export type ScormSettings = components['schemas']['ScormSettings']
export type ScormVersion = components['schemas']['ScormVersion']
export type ScormGradingMethod = components['schemas']['ScormGradingMethod']
export type ScormAttempt = components['schemas']['ScormAttempt']
export type ScormAttemptStatus = components['schemas']['ScormAttemptStatus']
export type ScormCompletionStatus = components['schemas']['ScormCompletionStatus']
export type ScormSuccessStatus = components['schemas']['ScormSuccessStatus']
export type ScormScoState = components['schemas']['ScormScoState']
export type ScormLaunch = components['schemas']['ScormLaunch']
export type ScormValues = Readonly<components['schemas']['ScormValues']>
export type ScormAttemptRow = components['schemas']['ScormAttemptRow']
export type ScormAttemptPage = components['schemas']['ScormAttemptPage']

/** The multipart fields of a new package activity. */
export interface NewScorm {
  readonly title: string
  readonly summary: string
  readonly is_visible: boolean
  readonly max_score: number
  /** Null removes the setting, as do the times below. */
  readonly max_attempts: number | null
  readonly grading_method: ScormGradingMethod
  readonly passing_score: number | null
  readonly open_at: string | null
  readonly close_at: string | null
  readonly file: File
}

/** Without a file the current package stays, without a time the current time. */
export interface ScormChange extends Omit<NewScorm, 'file' | 'open_at' | 'close_at'> {
  readonly open_at?: string | null
  readonly close_at?: string | null
  readonly file?: File
}
