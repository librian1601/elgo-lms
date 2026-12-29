import type {
  CertificateElement,
  CertificateGradeBand,
  CertificateTranscriptConfig,
} from '../types.ts'

/* The limits mirror modules/certificate/transcript.go, which enforces them. */
export const MAX_GRADE_BANDS = 12
export const MAX_TRANSCRIPT_TITLE_LENGTH = 120
export const MAX_LETTER_LENGTH = 10
export const MAX_PREDICATE_LENGTH = 60
export const MAX_SCORE = 100

/** The final grade of the sample certificate, on the canvas and in the PDF preview. */
export const SAMPLE_FINAL_PERCENT = 92.5

export type TranscriptErrorKey =
  | 'transcriptTitleTooLong'
  | 'tooManyBands'
  | 'bandScoreInvalid'
  | 'bandScoreTaken'
  | 'bandBlank'
  | 'letterTooLong'
  | 'predicateTooLong'

/** Hundredths, as the server stores a minimum. */
export function roundScore(value: number): number {
  return Math.round(value * 100) / 100
}

/** The scale from its highest band to its lowest, as the server returns it. */
export function sortScale(scale: readonly CertificateGradeBand[]): CertificateGradeBand[] {
  return [...scale].sort((a, b) => b.min_score - a.min_score)
}

/** The highest band that a percentage reaches, or null below all of them. */
export function bandOf(
  percent: number,
  scale: readonly CertificateGradeBand[],
): CertificateGradeBand | null {
  return sortScale(scale).find((band) => percent >= band.min_score) ?? null
}

/** The lowest minimum when some grades are below it, or null when the scale covers all. */
export function uncoveredBelow(scale: readonly CertificateGradeBand[]): number | null {
  const lowest = sortScale(scale).at(-1)
  return lowest === undefined || lowest.min_score <= 0 ? null : lowest.min_score
}

/** Adds an empty band with a minimum that no other band has. */
export function addBand(scale: readonly CertificateGradeBand[]): CertificateGradeBand[] {
  if (scale.length >= MAX_GRADE_BANDS) {
    return [...scale]
  }
  const taken = new Set(scale.map((band) => roundScore(band.min_score)))
  let minimum = MAX_SCORE - 5
  while (minimum > 0 && taken.has(minimum)) {
    minimum -= 5
  }
  while (taken.has(minimum)) {
    minimum += 1
  }
  return [...scale, { min_score: minimum, letter: '', predicate: '' }]
}

export function isSameScale(
  a: readonly CertificateGradeBand[],
  b: readonly CertificateGradeBand[],
): boolean {
  return (
    a.length === b.length &&
    a.every((band, index) => {
      const other = b[index]
      return (
        other !== undefined &&
        band.min_score === other.min_score &&
        band.letter === other.letter &&
        band.predicate === other.predicate
      )
    })
  )
}

export function isSameTranscript(
  a: CertificateTranscriptConfig,
  b: CertificateTranscriptConfig,
): boolean {
  return (
    a.enabled === b.enabled &&
    a.mode === b.mode &&
    a.title === b.title &&
    a.show_letter_grade === b.show_letter_grade &&
    a.show_predicate === b.show_predicate &&
    a.show_item_weights === b.show_item_weights &&
    isSameScale(a.grade_scale, b.grade_scale)
  )
}

/** The form that is sent: trimmed, and with the scale in order. */
export function cleanTranscript(config: CertificateTranscriptConfig): CertificateTranscriptConfig {
  return {
    ...config,
    title: config.title.trim(),
    grade_scale: sortScale(
      config.grade_scale.map((band) => ({
        min_score: roundScore(band.min_score),
        letter: band.letter.trim(),
        predicate: band.predicate.trim(),
      })),
    ),
  }
}

/** Whether the first page prints a letter or a predicate, which the scale decides. */
export function usesScale(elements: readonly CertificateElement[]): boolean {
  return elements.some(
    (element) => element.key === '{{final_letter}}' || element.key === '{{final_predicate}}',
  )
}

function lengthOf(text: string): number {
  return Array.from(text.trim()).length
}

/** Problems by field, named as the server names them. */
export function validateTranscript(
  config: CertificateTranscriptConfig,
): Record<string, TranscriptErrorKey> {
  const errors: Record<string, TranscriptErrorKey> = {}
  if (lengthOf(config.title) > MAX_TRANSCRIPT_TITLE_LENGTH) {
    errors['transcript_config.title'] = 'transcriptTitleTooLong'
  }
  if (config.grade_scale.length > MAX_GRADE_BANDS) {
    errors['transcript_config.grade_scale'] = 'tooManyBands'
  }
  const taken = new Set<number>()
  config.grade_scale.forEach((band, index) => {
    const field = `transcript_config.grade_scale[${index}]`
    const minimum = roundScore(band.min_score)
    if (!Number.isFinite(minimum) || band.min_score < 0 || band.min_score > MAX_SCORE) {
      errors[`${field}.min_score`] = 'bandScoreInvalid'
    } else if (taken.has(minimum)) {
      errors[`${field}.min_score`] = 'bandScoreTaken'
    }
    taken.add(minimum)
    if (lengthOf(band.letter) > MAX_LETTER_LENGTH) {
      errors[`${field}.letter`] = 'letterTooLong'
    } else if (lengthOf(band.letter) === 0 && lengthOf(band.predicate) === 0) {
      errors[`${field}.letter`] = 'bandBlank'
    }
    if (lengthOf(band.predicate) > MAX_PREDICATE_LENGTH) {
      errors[`${field}.predicate`] = 'predicateTooLong'
    }
  })
  return errors
}
