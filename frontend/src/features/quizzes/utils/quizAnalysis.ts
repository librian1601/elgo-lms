import type { QuestionKind, QuizItemAnalysis } from '../types.ts'

export type FacilityBand = 'none' | 'very_easy' | 'easy' | 'moderate' | 'hard' | 'very_hard'

export type DiscriminationBand = 'none' | 'excellent' | 'good' | 'fair' | 'weak' | 'review'

export type ItemQualityFilter = 'all' | 'review' | 'good'

export interface ItemAnalysisFilter {
  readonly search: string
  /** '' = all sections, '__unsectioned__' = outside any sub-test, else section UUID. */
  readonly sectionId: string
  /** '' = all kinds, else a QuestionKind. */
  readonly kind: '' | QuestionKind
  readonly quality: ItemQualityFilter
}

export const UNSECTIONED_FILTER = '__unsectioned__'

/**
 * Classifies a 0–100% facility index into standard academic difficulty bands.
 * Returns 'none' when insufficient graded responses exist.
 */
export function classifyFacility(facility: number | null): FacilityBand {
  if (facility === null || !Number.isFinite(facility)) {
    return 'none'
  }
  if (facility >= 85) {
    return 'very_easy'
  }
  if (facility >= 70) {
    return 'easy'
  }
  if (facility >= 40) {
    return 'moderate'
  }
  if (facility >= 20) {
    return 'hard'
  }
  return 'very_hard'
}

/**
 * Classifies corrected item-total correlation (r_it) into standard
 * psychometric discrimination tiers.
 */
export function classifyDiscrimination(r: number | null): DiscriminationBand {
  if (r === null || !Number.isFinite(r)) {
    return 'none'
  }
  if (r >= 0.4) {
    return 'excellent'
  }
  if (r >= 0.25) {
    return 'good'
  }
  if (r >= 0.15) {
    return 'fair'
  }
  if (r >= 0) {
    return 'weak'
  }
  return 'review'
}

/**
 * Flags a graded item for instructor review when its discrimination is negative
 * or low (< 0.15) or its facility index is at an extreme (< 20% or > 90%).
 */
export function needsItemReview(
  item: Pick<QuizItemAnalysis, 'graded_count' | 'facility_index' | 'discrimination_r'>,
): boolean {
  if (item.graded_count <= 0) {
    return false
  }
  if (item.discrimination_r !== null && item.discrimination_r < 0.15) {
    return true
  }
  if (item.facility_index !== null && (item.facility_index < 20 || item.facility_index > 90)) {
    return true
  }
  return false
}

/** Filters item analysis rows by search text, sub-test, question kind, and quality flag. */
export function filterAnalysisItems(
  items: readonly QuizItemAnalysis[],
  filter: ItemAnalysisFilter,
): QuizItemAnalysis[] {
  const q = filter.search.trim().toLocaleLowerCase()
  return items.filter((item) => {
    if (filter.sectionId === UNSECTIONED_FILTER) {
      if (item.section_id !== null) {
        return false
      }
    } else if (filter.sectionId !== '') {
      if (item.section_id !== filter.sectionId) {
        return false
      }
    }

    if (filter.kind !== '' && item.kind !== filter.kind) {
      return false
    }

    if (filter.quality === 'review' && !needsItemReview(item)) {
      return false
    }
    if (filter.quality === 'good' && (item.graded_count <= 0 || needsItemReview(item))) {
      return false
    }

    if (q !== '') {
      const hay = [
        item.prompt_preview,
        item.category_name,
        item.section_title ?? '',
        String(item.position),
      ]
        .join(' ')
        .toLocaleLowerCase()
      if (!hay.includes(q)) {
        return false
      }
    }

    return true
  })
}

/** Formats duration in seconds into mm:ss or hh:mm:ss, or '–' when unset. */
export function formatReportDuration(seconds: number | null): string {
  if (seconds === null || !Number.isFinite(seconds) || seconds < 0) {
    return '–'
  }
  const total = Math.round(seconds)
  const hours = Math.floor(total / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  const secs = total % 60
  const pad = (n: number) => String(n).padStart(2, '0')
  return hours > 0 ? `${pad(hours)}:${pad(minutes)}:${pad(secs)}` : `${pad(minutes)}:${pad(secs)}`
}

/** Counts how many items in the list are flagged for review. */
export function countReviewItems(
  items: readonly Pick<QuizItemAnalysis, 'graded_count' | 'facility_index' | 'discrimination_r'>[],
): number {
  let count = 0
  for (const item of items) {
    if (needsItemReview(item)) {
      count += 1
    }
  }
  return count
}
