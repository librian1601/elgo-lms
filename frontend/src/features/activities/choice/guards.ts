import type {
  Choice,
  ChoiceOption,
  ChoiceOptionDraft,
  ChoiceRespondent,
  ChoiceShowResults,
} from './types.ts'

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function isChoiceShowResults(value: unknown): value is ChoiceShowResults {
  return (
    value === 'never' ||
    value === 'after_answer' ||
    value === 'after_close' ||
    value === 'always'
  )
}

export function isChoiceRespondent(value: unknown): value is ChoiceRespondent {
  return (
    isRecord(value) &&
    typeof value['user_id'] === 'string' &&
    typeof value['full_name'] === 'string' &&
    typeof value['responded_at'] === 'string'
  )
}

export function isChoiceOption(value: unknown): value is ChoiceOption {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['label'] === 'string' &&
    typeof value['position'] === 'number' &&
    typeof value['is_full'] === 'boolean' &&
    (value['respondents'] === undefined ||
      (Array.isArray(value['respondents']) && value['respondents'].every(isChoiceRespondent)))
  )
}

export function isChoice(value: unknown): value is Choice {
  return (
    isRecord(value) &&
    isRecord(value['activity']) &&
    typeof value['activity']['id'] === 'string' &&
    typeof value['allow_update'] === 'boolean' &&
    typeof value['allow_multiple'] === 'boolean' &&
    isChoiceShowResults(value['show_results']) &&
    typeof value['show_names'] === 'boolean' &&
    Array.isArray(value['options']) &&
    value['options'].every(isChoiceOption) &&
    Array.isArray(value['my_option_ids']) &&
    value['my_option_ids'].every((id) => typeof id === 'string') &&
    typeof value['results_visible'] === 'boolean' &&
    typeof value['is_open'] === 'boolean' &&
    typeof value['can_respond'] === 'boolean' &&
    typeof value['can_manage'] === 'boolean'
  )
}

/** Computes rounded whole percentage (0–100) for a choice option bar. */
export function computeChoicePercent(optionCount: number, totalBase: number): number {
  if (totalBase <= 0 || optionCount <= 0) {
    return 0
  }
  return Math.min(100, Math.round((optionCount / totalBase) * 100))
}

/** Computes the denominator for option bars: distinct respondents (or total votes). */
export function choiceBarDenominator(
  options: readonly ChoiceOption[],
  totalResponses: number | null | undefined,
): number {
  if (typeof totalResponses === 'number' && totalResponses > 0) {
    return totalResponses
  }
  return options.reduce((sum, opt) => sum + (opt.response_count ?? 0), 0)
}

/** Toggles an option selection in single-select or multi-select mode. */
export function toggleOptionSelection(
  current: readonly string[],
  optionId: string,
  allowMultiple: boolean,
): readonly string[] {
  if (!allowMultiple) {
    return [optionId]
  }
  if (current.includes(optionId)) {
    return current.filter((id) => id !== optionId)
  }
  return [...current, optionId]
}

/** Reports whether two option ID selections differ (order-insensitive). */
export function sameSelection(a: readonly string[], b: readonly string[]): boolean {
  if (a.length !== b.length) {
    return false
  }
  const setA = new Set(a)
  return b.every((id) => setA.has(id))
}

export type ChoiceOptionDraftProblem =
  | { readonly kind: 'min_options' }
  | { readonly kind: 'empty_label'; readonly index: number }
  | { readonly kind: 'invalid_quota'; readonly index: number }

export interface ParsedChoiceOption {
  readonly id?: string
  readonly label: string
  readonly max_answers: number | null
}

/** Validates and parses editable option rows before sending create/update requests. */
export function parseChoiceOptionsDraft(
  options: readonly ChoiceOptionDraft[],
):
  | { readonly ok: true; readonly items: readonly ParsedChoiceOption[] }
  | { readonly ok: false; readonly problem: ChoiceOptionDraftProblem } {
  if (options.length < 2) {
    return { ok: false, problem: { kind: 'min_options' } }
  }
  const items: ParsedChoiceOption[] = []
  for (let i = 0; i < options.length; i += 1) {
    const opt = options[i]
    if (opt === undefined) {
      continue
    }
    const label = opt.label.trim()
    if (label === '') {
      return { ok: false, problem: { kind: 'empty_label', index: i } }
    }
    const rawQuota = opt.maxAnswers.trim()
    let maxAnswers: number | null = null
    if (rawQuota !== '') {
      if (!/^\d+$/.test(rawQuota)) {
        return { ok: false, problem: { kind: 'invalid_quota', index: i } }
      }
      const parsed = Number.parseInt(rawQuota, 10)
      if (!Number.isSafeInteger(parsed) || parsed < 1 || parsed > 100000) {
        return { ok: false, problem: { kind: 'invalid_quota', index: i } }
      }
      maxAnswers = parsed
    }
    items.push({
      ...(opt.id !== undefined ? { id: opt.id } : {}),
      label,
      max_answers: maxAnswers,
    })
  }
  return { ok: true, items }
}
