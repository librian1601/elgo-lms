import type { AttemptOption, QuestionKind, QuestionOption, QuestionPayload } from '../types.ts'
import { hasRichTextContent } from './questionCategories.ts'

/** The server refuses weights above this. */
export const MAX_OPTION_WEIGHT = 1000

/** Weights by position: N down to 1, or 1 up to N. */
export type WeightPresetDirection = 'desc' | 'asc'

/** The weights of count options, by position: N…1 when descending, 1…N when ascending. */
export function presetWeights(count: number, direction: WeightPresetDirection): number[] {
  const n = Math.max(0, Math.floor(count))
  return Array.from({ length: n }, (_, index) => (direction === 'desc' ? n - index : index + 1))
}

/**
 * The weight inputs of options after a preset, keyed by option id. Options
 * keep their order; only their weights change.
 */
export function presetWeightInputs(
  options: readonly { readonly id: string }[],
  direction: WeightPresetDirection,
): Record<string, string> {
  const weights = presetWeights(options.length, direction)
  const inputs: Record<string, string> = {}
  options.forEach((option, index) => {
    inputs[option.id] = String(weights[index] ?? 0)
  })
  return inputs
}

/**
 * Parses a weight as typed ("5", "2,5", "0.25"): a number from 0 to 1000 with
 * at most four decimals, else null.
 */
export function parseWeight(input: string): number | null {
  const normalized = input.trim().replace(',', '.')
  if (!/^\d+(?:\.\d{1,4})?$/.test(normalized)) {
    return null
  }
  const value = Number(normalized)
  return Number.isFinite(value) && value <= MAX_OPTION_WEIGHT ? value : null
}

/** The highest weight among options, 0 when none is set. */
export function maxOptionWeight(options: readonly { readonly weight?: number }[]): number {
  let highest = 0
  for (const option of options) {
    if (option.weight !== undefined && option.weight > highest) {
      highest = option.weight
    }
  }
  return highest
}

export type WeightedOptionsProblem = 'too_few' | 'missing_weight' | 'invalid_weight' | 'all_zero'

export type WeightedOptionsCheck =
  | { readonly ok: true; readonly options: QuestionOption[]; readonly maxWeight: number }
  | { readonly ok: false; readonly problem: WeightedOptionsProblem }

/**
 * Checks the options of a weighted question draft as the server will: at
 * least two options with content, each with a weight from 0 to 1000, and one
 * weight above 0. Blank option rows are dropped first.
 */
export function checkWeightedOptions(
  options: readonly { readonly id: string; readonly text: string }[],
  weights: Readonly<Record<string, string>>,
): WeightedOptionsCheck {
  const filled = options.filter((option) => hasRichTextContent(option.text))
  if (filled.length < 2) {
    return { ok: false, problem: 'too_few' }
  }
  const checked: QuestionOption[] = []
  for (const option of filled) {
    const raw = weights[option.id] ?? ''
    if (raw.trim() === '') {
      return { ok: false, problem: 'missing_weight' }
    }
    const weight = parseWeight(raw)
    if (weight === null) {
      return { ok: false, problem: 'invalid_weight' }
    }
    checked.push({ id: option.id, text: option.text, weight })
  }
  const maxWeight = maxOptionWeight(checked)
  if (maxWeight <= 0) {
    return { ok: false, problem: 'all_zero' }
  }
  return { ok: true, options: checked, maxWeight }
}

/** The weight inputs of a stored question's options, keyed by option id. */
export function weightInputsOf(options: readonly QuestionOption[] | undefined): Record<string, string> {
  const inputs: Record<string, string> = {}
  for (const option of options ?? []) {
    if (option.weight !== undefined) {
      inputs[option.id] = String(option.weight)
    }
  }
  return inputs
}

/**
 * What switching a draft to another kind changes: a weighted question gets
 * descending weights for options that have none yet, and default points of
 * 1 become the highest weight.
 */
export function weightedKindChanges(
  draft: {
    readonly options: readonly { readonly id: string }[]
    readonly weights: Readonly<Record<string, string>>
    readonly points: string
  },
  kind: QuestionKind,
): { weights?: Record<string, string>; points?: string } {
  if (kind !== 'weighted_mcq') {
    return {}
  }
  const unset = draft.options.every((option) => (draft.weights[option.id] ?? '').trim() === '')
  if (!unset) {
    return {}
  }
  const weights = presetWeightInputs(draft.options, 'desc')
  return pointsFollowPreset(draft.points, draft.options.length) === null
    ? { weights }
    : { weights, points: String(draft.options.length) }
}

/** The points after a preset over n options: N when they were still 1, else null to keep them. */
export function pointsFollowPreset(points: string, n: number): string | null {
  return points.trim() === '1' && n > 0 ? String(n) : null
}

/** One option of a weighted question as shown with the results. */
export interface WeightedOptionView {
  readonly id: string
  readonly text: string
  /** Its position in the order shown, for the letter. */
  readonly index: number
  /** Null when the answer key did not reveal it. */
  readonly weight: number | null
  /** One of the highest weights. */
  readonly best: boolean
  readonly chosen: boolean
}

/**
 * Lines up the options in the order they were shown with the weights the
 * answer key reveals, marking the chosen option and every highest-weight one.
 * Without weights in the key no option is marked best.
 */
export function weightedOptionViews(
  shown: readonly AttemptOption[],
  answerKey: Pick<QuestionPayload, 'options'> | undefined,
  chosenId: string | undefined,
): WeightedOptionView[] {
  const weights = new Map<string, number>()
  for (const option of answerKey?.options ?? []) {
    if (option.weight !== undefined) {
      weights.set(option.id, option.weight)
    }
  }
  let highest = 0
  for (const weight of weights.values()) {
    highest = Math.max(highest, weight)
  }
  return shown.map((option, index) => {
    const weight = weights.get(option.id) ?? null
    return {
      id: option.id,
      text: option.text,
      index,
      weight,
      best: weight !== null && highest > 0 && weight >= highest,
      chosen: chosenId !== undefined && chosenId === option.id,
    }
  })
}

/** The options of a weighted question by id, for weight badges in lists. */
export function weightsById(options: readonly QuestionOption[] | undefined): ReadonlyMap<string, number> {
  const weights = new Map<string, number>()
  for (const option of options ?? []) {
    if (option.weight !== undefined) {
      weights.set(option.id, option.weight)
    }
  }
  return weights
}

/** Whether any listed question is weighted. */
export function hasWeightedQuestion(
  questions: readonly { readonly question?: { readonly kind: QuestionKind } }[],
): boolean {
  return questions.some((entry) => entry.question?.kind === 'weighted_mcq')
}
