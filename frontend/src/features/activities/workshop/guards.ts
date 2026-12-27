import { isActivity } from '../guards.ts'
import type {
  WorkshopAllocation,
  WorkshopAllocationList,
  WorkshopAssessmentDetail,
  WorkshopAssessmentScore,
  WorkshopAssessmentStatus,
  WorkshopAssessmentSummary,
  WorkshopAttachment,
  WorkshopAutoAllocateResult,
  WorkshopCriterion,
  WorkshopCriterionList,
  WorkshopDetail,
  WorkshopGradeReport,
  WorkshopGradeRow,
  WorkshopPeerSubmission,
  WorkshopPerson,
  WorkshopPhase,
  WorkshopSettings,
  WorkshopStats,
  WorkshopSubmission,
  WorkshopSubmissionDetail,
  WorkshopSubmissionList,
} from './types.ts'

export const WORKSHOP_PHASES: readonly WorkshopPhase[] = [
  'setup',
  'submission',
  'assessment',
  'grading',
  'closed',
]

export const MIN_PEERS_PER_SUBMISSION = 1
export const MAX_PEERS_PER_SUBMISSION = 20
export const MAX_WORKSHOP_SCORE = 9999.99
export const MAX_CRITERION_WEIGHT = 999.99

const PHASE_SET: ReadonlySet<string> = new Set<WorkshopPhase>(WORKSHOP_PHASES)
const STATUS_SET: ReadonlySet<string> = new Set<WorkshopAssessmentStatus>(['pending', 'submitted'])

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function parseDecimal(input: string): number | null {
  const normalized = input.trim().replace(',', '.')
  if (!/^\d+(\.\d+)?$/.test(normalized)) {
    return null
  }
  return Number(normalized)
}

const isString = (v: unknown): v is string => typeof v === 'string'
const isNumber = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v)
const isBool = (v: unknown): v is boolean => typeof v === 'boolean'

function optional(value: unknown, check: (item: unknown) => boolean): boolean {
  return value === undefined || check(value)
}

function listOf<T>(value: unknown, check: (item: unknown) => item is T): value is T[] {
  return Array.isArray(value) && value.every(check)
}

export function isWorkshopPhase(value: unknown): value is WorkshopPhase {
  return isString(value) && PHASE_SET.has(value)
}

export function isWorkshopPerson(value: unknown): value is WorkshopPerson {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['full_name']) &&
    optional(value['email'], isString) &&
    optional(value['avatar_url'], isString)
  )
}

export function isWorkshopSettings(value: unknown): value is WorkshopSettings {
  return (
    isRecord(value) &&
    isString(value['activity_id']) &&
    isWorkshopPhase(value['phase']) &&
    isNumber(value['submission_max_score']) &&
    isNumber(value['assessment_max_score']) &&
    isNumber(value['peers_per_submission']) &&
    isBool(value['allow_late_submissions']) &&
    isBool(value['anonymous_peer_review']) &&
    optional(value['submission_start_at'], isString) &&
    optional(value['submission_end_at'], isString) &&
    optional(value['assessment_start_at'], isString) &&
    optional(value['assessment_end_at'], isString) &&
    isString(value['instructions_html']) &&
    isString(value['assessment_instructions_html']) &&
    isString(value['created_at']) &&
    isString(value['updated_at'])
  )
}

export function isWorkshopCriterion(value: unknown): value is WorkshopCriterion {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['activity_id']) &&
    isNumber(value['position']) &&
    isString(value['title']) &&
    isString(value['description']) &&
    isNumber(value['max_points']) &&
    isNumber(value['weight']) &&
    isBool(value['locked']) &&
    isString(value['created_at']) &&
    isString(value['updated_at'])
  )
}

export function isWorkshopCriterionList(value: unknown): value is WorkshopCriterionList {
  return isRecord(value) && listOf(value['items'], isWorkshopCriterion)
}

export function isWorkshopAttachment(value: unknown): value is WorkshopAttachment {
  return (
    isRecord(value) &&
    isString(value['file_name']) &&
    isNumber(value['file_size']) &&
    isString(value['mime_type']) &&
    isString(value['download_url']) &&
    isString(value['download_expires_at'])
  )
}

export function isWorkshopSubmission(value: unknown): value is WorkshopSubmission {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['activity_id']) &&
    optional(value['author'], isWorkshopPerson) &&
    isString(value['title']) &&
    isString(value['content_html']) &&
    optional(value['attachment'], isWorkshopAttachment) &&
    isString(value['submitted_at']) &&
    isString(value['updated_at']) &&
    optional(value['computed_grade'], isNumber) &&
    optional(value['override_grade'], isNumber) &&
    optional(value['effective_grade'], isNumber) &&
    optional(value['teacher_feedback'], isString) &&
    optional(value['graded_at'], isString) &&
    isNumber(value['reviews_received_count']) &&
    isNumber(value['reviews_assigned_count'])
  )
}

export function isWorkshopSubmissionList(value: unknown): value is WorkshopSubmissionList {
  return isRecord(value) && listOf(value['items'], isWorkshopSubmission)
}

export function isWorkshopAssessmentScore(value: unknown): value is WorkshopAssessmentScore {
  return (
    isRecord(value) &&
    isString(value['criterion_id']) &&
    isNumber(value['points']) &&
    isString(value['comment'])
  )
}

export function isWorkshopAssessmentSummary(value: unknown): value is WorkshopAssessmentSummary {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['submission_id']) &&
    isString(value['submission_title']) &&
    optional(value['author'], isWorkshopPerson) &&
    optional(value['reviewer'], isWorkshopPerson) &&
    isString(value['status']) &&
    STATUS_SET.has(value['status']) &&
    isString(value['overall_feedback']) &&
    optional(value['total_score'], isNumber) &&
    optional(value['grading_grade'], isNumber) &&
    optional(value['override_grading_grade'], isNumber) &&
    optional(value['submitted_at'], isString) &&
    isString(value['created_at']) &&
    isString(value['updated_at']) &&
    optional(value['scores'], (items) => listOf(items, isWorkshopAssessmentScore))
  )
}

export function isWorkshopPeerSubmission(value: unknown): value is WorkshopPeerSubmission {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['title']) &&
    isString(value['content_html']) &&
    optional(value['attachment'], isWorkshopAttachment) &&
    optional(value['author'], isWorkshopPerson) &&
    isString(value['submitted_at'])
  )
}

export function isWorkshopAssessmentDetail(value: unknown): value is WorkshopAssessmentDetail {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['activity_id']) &&
    isString(value['status']) &&
    STATUS_SET.has(value['status']) &&
    isWorkshopPhase(value['phase']) &&
    isBool(value['anonymous_peer_review']) &&
    isBool(value['can_edit']) &&
    isNumber(value['submission_max_score']) &&
    optional(value['reviewer'], isWorkshopPerson) &&
    isString(value['overall_feedback']) &&
    optional(value['total_score'], isNumber) &&
    optional(value['grading_grade'], isNumber) &&
    optional(value['submitted_at'], isString) &&
    isWorkshopPeerSubmission(value['submission']) &&
    listOf(value['criteria'], isWorkshopCriterion) &&
    listOf(value['scores'], isWorkshopAssessmentScore) &&
    isString(value['created_at']) &&
    isString(value['updated_at'])
  )
}

export function isWorkshopSubmissionDetail(value: unknown): value is WorkshopSubmissionDetail {
  return (
    isRecord(value) &&
    isWorkshopSubmission(value['submission']) &&
    listOf(value['criteria'], isWorkshopCriterion) &&
    listOf(value['assessments'], isWorkshopAssessmentSummary)
  )
}

function isWorkshopStats(value: unknown): value is WorkshopStats {
  return (
    isRecord(value) &&
    isNumber(value['criteria_count']) &&
    isNumber(value['submissions_count']) &&
    isNumber(value['allocations_count']) &&
    isNumber(value['assessments_submitted_count']) &&
    isNumber(value['graded_submissions_count'])
  )
}

export function isWorkshopDetail(value: unknown): value is WorkshopDetail {
  return (
    isRecord(value) &&
    isActivity(value['activity']) &&
    isWorkshopSettings(value['settings']) &&
    listOf(value['criteria'], isWorkshopCriterion) &&
    isWorkshopStats(value['stats']) &&
    optional(value['my_submission'], isWorkshopSubmission) &&
    listOf(value['my_assessments'], isWorkshopAssessmentSummary) &&
    listOf(value['received_assessments'], isWorkshopAssessmentSummary) &&
    optional(value['my_assessment_grade'], isNumber) &&
    isBool(value['can_manage']) &&
    isBool(value['can_submit']) &&
    isBool(value['can_assess']) &&
    isNumber(value['max_upload_bytes'])
  )
}

export function isWorkshopAllocation(value: unknown): value is WorkshopAllocation {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['submission_id']) &&
    isString(value['submission_title']) &&
    isWorkshopPerson(value['author']) &&
    isWorkshopPerson(value['reviewer']) &&
    isString(value['status']) &&
    STATUS_SET.has(value['status']) &&
    optional(value['total_score'], isNumber) &&
    optional(value['submitted_at'], isString) &&
    isString(value['created_at'])
  )
}

export function isWorkshopAllocationList(value: unknown): value is WorkshopAllocationList {
  return (
    isRecord(value) &&
    listOf(value['allocations'], isWorkshopAllocation) &&
    listOf(value['submissions'], isWorkshopSubmission) &&
    listOf(value['reviewers'], isWorkshopPerson)
  )
}

export function isWorkshopAutoAllocateResult(value: unknown): value is WorkshopAutoAllocateResult {
  return (
    isRecord(value) &&
    isNumber(value['created_count']) &&
    isNumber(value['total_allocations']) &&
    listOf(value['allocations'], isWorkshopAllocation)
  )
}

export function isWorkshopGradeRow(value: unknown): value is WorkshopGradeRow {
  return (
    isRecord(value) &&
    isWorkshopPerson(value['user']) &&
    optional(value['submission_id'], isString) &&
    optional(value['submission_title'], isString) &&
    optional(value['submitted_at'], isString) &&
    isNumber(value['reviews_received_count']) &&
    optional(value['computed_submission_grade'], isNumber) &&
    optional(value['override_submission_grade'], isNumber) &&
    optional(value['effective_submission_grade'], isNumber) &&
    optional(value['teacher_feedback'], isString) &&
    isNumber(value['allocations_total']) &&
    isNumber(value['allocations_completed']) &&
    optional(value['computed_assessment_grade'], isNumber) &&
    optional(value['override_assessment_grade'], isNumber) &&
    optional(value['effective_assessment_grade'], isNumber)
  )
}

export function isWorkshopGradeReport(value: unknown): value is WorkshopGradeReport {
  return (
    isRecord(value) &&
    isNumber(value['submission_max_score']) &&
    isNumber(value['assessment_max_score']) &&
    optional(value['calculated_at'], isString) &&
    listOf(value['rows'], isWorkshopGradeRow)
  )
}

// ---- Pure Business & Validation Helpers ----

export function workshopPhaseIndex(phase: WorkshopPhase): number {
  return WORKSHOP_PHASES.indexOf(phase)
}

/** Checks whether entering targetPhase satisfies rubric prerequisites. */
export function canEnterWorkshopPhase(targetPhase: WorkshopPhase, criteriaCount: number): boolean {
  if (targetPhase === 'assessment' && criteriaCount < 1) {
    return false
  }
  return true
}

function hasAtMostTwoDecimals(n: number): boolean {
  const scaled = n * 100
  return Math.abs(scaled - Math.round(scaled)) < 1e-6
}

export function parseWorkshopPositiveScore(
  raw: string,
  maxLimit = MAX_WORKSHOP_SCORE,
): { readonly ok: true; readonly value: number } | { readonly ok: false } {
  const value = parseDecimal(raw)
  if (
    value === null ||
    !Number.isFinite(value) ||
    value <= 0 ||
    value > maxLimit ||
    !hasAtMostTwoDecimals(value)
  ) {
    return { ok: false }
  }
  return { ok: true, value: Math.round(value * 100) / 100 }
}

export function parseWorkshopPeers(
  raw: string,
): { readonly ok: true; readonly value: number } | { readonly ok: false } {
  const trimmed = raw.trim()
  if (!/^\d+$/.test(trimmed)) {
    return { ok: false }
  }
  const parsed = Number.parseInt(trimmed, 10)
  if (parsed < MIN_PEERS_PER_SUBMISSION || parsed > MAX_PEERS_PER_SUBMISSION) {
    return { ok: false }
  }
  return { ok: true, value: parsed }
}

export function parseOptionalGradeOverride(
  raw: string,
  maxScore: number,
): { readonly ok: true; readonly value: number | null } | { readonly ok: false } {
  const trimmed = raw.trim()
  if (trimmed === '') {
    return { ok: true, value: null }
  }
  const value = parseDecimal(trimmed)
  if (
    value === null ||
    !Number.isFinite(value) ||
    value < 0 ||
    value > maxScore ||
    !hasAtMostTwoDecimals(value)
  ) {
    return { ok: false }
  }
  return { ok: true, value: Math.round(value * 100) / 100 }
}

export interface CriterionDraft {
  readonly title: string
  readonly description: string
  readonly maxPoints: string
  readonly weight: string
}

export type CriterionDraftProblem =
  | { readonly field: 'title'; readonly kind: 'required' }
  | { readonly field: 'max_points'; readonly kind: 'invalid' }
  | { readonly field: 'weight'; readonly kind: 'invalid' }

export function parseCriterionDraft(
  draft: CriterionDraft,
):
  | {
      readonly ok: true
      readonly value: {
        readonly title: string
        readonly description: string
        readonly max_points: number
        readonly weight: number
      }
    }
  | { readonly ok: false; readonly problem: CriterionDraftProblem } {
  const title = draft.title.trim()
  if (title === '') {
    return { ok: false, problem: { field: 'title', kind: 'required' } }
  }
  const maxPoints = parseWorkshopPositiveScore(draft.maxPoints, MAX_WORKSHOP_SCORE)
  if (!maxPoints.ok) {
    return { ok: false, problem: { field: 'max_points', kind: 'invalid' } }
  }
  const weight = parseWorkshopPositiveScore(draft.weight, MAX_CRITERION_WEIGHT)
  if (!weight.ok) {
    return { ok: false, problem: { field: 'weight', kind: 'invalid' } }
  }
  return {
    ok: true,
    value: {
      title,
      description: draft.description.trim(),
      max_points: maxPoints.value,
      weight: weight.value,
    },
  }
}

export interface ScoreDraftEntry {
  readonly points: string
  readonly comment: string
}

export type AssessmentDraftProblem =
  | { readonly criterionId: string; readonly kind: 'missing' }
  | { readonly criterionId: string; readonly kind: 'out_of_range'; readonly maxPoints: number }

export function parseAssessmentScoresDraft(
  criteria: readonly WorkshopCriterion[],
  drafts: Readonly<Record<string, ScoreDraftEntry>>,
):
  | { readonly ok: true; readonly scores: WorkshopAssessmentScore[] }
  | { readonly ok: false; readonly problem: AssessmentDraftProblem } {
  const out: WorkshopAssessmentScore[] = []
  for (const criterion of criteria) {
    const entry = drafts[criterion.id]
    const raw = entry?.points.trim() ?? ''
    if (raw === '') {
      return { ok: false, problem: { criterionId: criterion.id, kind: 'missing' } }
    }
    const parsed = parseDecimal(raw)
    if (
      parsed === null ||
      !Number.isFinite(parsed) ||
      parsed < 0 ||
      parsed > criterion.max_points ||
      !hasAtMostTwoDecimals(parsed)
    ) {
      return {
        ok: false,
        problem: {
          criterionId: criterion.id,
          kind: 'out_of_range',
          maxPoints: criterion.max_points,
        },
      }
    }
    out.push({
      criterion_id: criterion.id,
      points: Math.round(parsed * 100) / 100,
      comment: entry?.comment.trim() ?? '',
    })
  }
  return { ok: true, scores: out }
}

/**
 * Computes a live weighted score preview on [0, submissionMaxScore] matching
 * backend `computeWeightedRubricScore`. Returns null until every criterion has
 * a valid numeric entry.
 */
export function computeDraftRubricPreview(
  criteria: readonly WorkshopCriterion[],
  drafts: Readonly<Record<string, ScoreDraftEntry>>,
  submissionMaxScore: number,
): number | null {
  if (criteria.length === 0 || submissionMaxScore <= 0) {
    return null
  }
  let weightedRatioSum = 0
  let weightSum = 0
  for (const criterion of criteria) {
    if (criterion.max_points <= 0 || criterion.weight <= 0) {
      continue
    }
    const entry = drafts[criterion.id]
    const raw = entry?.points.trim() ?? ''
    if (raw === '') {
      return null
    }
    const parsed = parseDecimal(raw)
    if (parsed === null || !Number.isFinite(parsed) || parsed < 0 || parsed > criterion.max_points) {
      return null
    }
    weightedRatioSum += (parsed / criterion.max_points) * criterion.weight
    weightSum += criterion.weight
  }
  if (weightSum === 0) {
    return null
  }
  return Math.round((weightedRatioSum / weightSum) * submissionMaxScore * 100) / 100
}

/**
 * Filters candidate reviewers for manual allocation so self-review and
 * already-assigned reviewers are excluded up front.
 */
export function eligibleManualReviewers(
  submission: WorkshopSubmission | undefined,
  reviewers: readonly WorkshopPerson[],
  allocations: readonly WorkshopAllocation[],
): readonly WorkshopPerson[] {
  if (submission === undefined) {
    return []
  }
  const assigned = new Set(
    allocations.filter((a) => a.submission_id === submission.id).map((a) => a.reviewer.id),
  )
  return reviewers.filter(
    (reviewer) => reviewer.id !== submission.author?.id && !assigned.has(reviewer.id),
  )
}
