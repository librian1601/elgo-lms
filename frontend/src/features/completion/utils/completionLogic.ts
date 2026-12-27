import type {
  BackgroundJobStatus,
  CompletionRuleMode,
  CourseActivityCompletion,
  SetActivityCompletionRuleRequest,
} from '../types.ts'

export interface CompletionFormDraft {
  readonly mode: CompletionRuleMode
  readonly requireView: boolean
  readonly requireSubmit: boolean
  readonly requireGrade: boolean
  readonly minGradePercent: string
  readonly prerequisiteIds: readonly string[]
}

export const EMPTY_COMPLETION_DRAFT: CompletionFormDraft = Object.freeze({
  mode: 'none',
  requireView: false,
  requireSubmit: false,
  requireGrade: false,
  minGradePercent: '',
  prerequisiteIds: [],
})

/** Activity kinds that produce submissions or learner responses tracked by eventbus. */
export function activitySupportsSubmit(kind: string): boolean {
  return (
    kind === 'assignment' ||
    kind === 'quiz' ||
    kind === 'choice' ||
    kind === 'forum' ||
    kind === 'feedback' ||
    kind === 'glossary' ||
    kind === 'sticky_notes' ||
    kind === 'wiki' ||
    kind === 'lesson' ||
    kind === 'workshop' ||
    kind === 'database' ||
    kind === 'imscp' ||
    kind === 'scorm' ||
    kind === 'h5p'
  )
}

/** Activity kinds that produce numeric grades tracked by eventbus. */
export function activitySupportsGrade(kind: string): boolean {
  return (
    kind === 'assignment' ||
    kind === 'quiz' ||
    kind === 'lesson' ||
    kind === 'workshop' ||
    kind === 'scorm'
  )
}

/** Whether an activity kind can serve as a prerequisite for other activities. */
export function activityCanBePrerequisite(kind: string): boolean {
  return kind !== 'text_media'
}

export function draftFromCompletionItem(
  item: CourseActivityCompletion | undefined,
): CompletionFormDraft {
  if (item === undefined) {
    return EMPTY_COMPLETION_DRAFT
  }
  return {
    mode: item.rule.mode,
    requireView: item.rule.require_view,
    requireSubmit: item.rule.require_submit,
    requireGrade: item.rule.require_grade,
    minGradePercent:
      item.rule.min_grade_percent !== undefined && item.rule.min_grade_percent !== null
        ? String(item.rule.min_grade_percent)
        : '',
    prerequisiteIds: [...item.prerequisite_ids],
  }
}

export function hasCompletionDraftChanges(
  current: CompletionFormDraft,
  initial: CompletionFormDraft,
): boolean {
  if (
    current.mode !== initial.mode ||
    current.requireView !== initial.requireView ||
    current.requireSubmit !== initial.requireSubmit ||
    current.requireGrade !== initial.requireGrade ||
    current.minGradePercent.trim() !== initial.minGradePercent.trim() ||
    current.prerequisiteIds.length !== initial.prerequisiteIds.length
  ) {
    return true
  }
  const initialSet = new Set(initial.prerequisiteIds)
  return current.prerequisiteIds.some((id) => !initialSet.has(id))
}

export type CompletionDraftError = 'auto_condition_required' | 'min_grade_range' | null

export function validateCompletionDraft(draft: CompletionFormDraft): CompletionDraftError {
  if (draft.mode !== 'auto') {
    return null
  }
  const rawMin = draft.minGradePercent.trim()
  const hasMinGrade = rawMin !== ''
  if (hasMinGrade) {
    const parsed = Number(rawMin)
    if (!Number.isFinite(parsed) || parsed < 0 || parsed > 100) {
      return 'min_grade_range'
    }
  }
  if (!draft.requireView && !draft.requireSubmit && !draft.requireGrade && !hasMinGrade) {
    return 'auto_condition_required'
  }
  return null
}

export function toCompletionRuleRequest(
  draft: CompletionFormDraft,
): SetActivityCompletionRuleRequest {
  if (draft.mode !== 'auto') {
    return {
      mode: draft.mode,
      require_view: false,
      require_submit: false,
      require_grade: false,
      min_grade_percent: null,
    }
  }
  const rawMin = draft.minGradePercent.trim()
  const parsedMin = rawMin === '' ? null : Math.round(Number(rawMin) * 100) / 100
  return {
    mode: 'auto',
    require_view: draft.requireView,
    require_submit: draft.requireSubmit,
    require_grade: draft.requireGrade || parsedMin !== null,
    min_grade_percent: parsedMin,
  }
}

export interface ParsedPrerequisiteBlock {
  readonly ids: readonly string[]
  readonly titles: readonly string[]
}

/** Extracts unmet prerequisite IDs and titles from a 403 prerequisite_not_met error. */
export function parsePrerequisiteBlock(error: unknown): ParsedPrerequisiteBlock | null {
  if (typeof error !== 'object' || error === null) {
    return null
  }
  const candidate = error as {
    readonly status?: unknown
    readonly code?: unknown
    readonly details?: unknown
  }
  if (candidate.status !== 403 || candidate.code !== 'prerequisite_not_met') {
    return null
  }
  const details =
    typeof candidate.details === 'object' && candidate.details !== null
      ? (candidate.details as Readonly<Record<string, unknown>>)
      : undefined
  const rawIds = typeof details?.['unmet_prerequisites'] === 'string' ? details['unmet_prerequisites'] : ''
  const rawTitles = typeof details?.['unmet_titles'] === 'string' ? details['unmet_titles'] : ''
  const ids = rawIds
    .split(',')
    .map((s) => s.trim())
    .filter((s) => s.length > 0)
  const titles = rawTitles
    .split(',')
    .map((s) => s.trim())
    .filter((s) => s.length > 0)
  return { ids, titles }
}

export function isTerminalJobStatus(status: BackgroundJobStatus | undefined): boolean {
  return status === 'completed' || status === 'failed'
}
