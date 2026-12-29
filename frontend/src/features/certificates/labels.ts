import type { TranslationKey, TranslationParams } from '../../core/i18n/index.ts'
import type { CertificateElement, CertificateElementKey, CertificateGradeBand } from './types.ts'
import type { BackgroundFileErrorKey, TemplateErrorKey } from './utils/certificateTemplate.ts'
import { SAMPLE_FINAL_PERCENT } from './utils/transcript.ts'

type Translate = (key: TranslationKey, params?: TranslationParams) => string

export const ELEMENT_KEY_LABELS: Readonly<Record<CertificateElementKey, TranslationKey>> = {
  '{{student_name}}': 'certificates.inspector.key.studentName',
  '{{course_title}}': 'certificates.inspector.key.courseTitle',
  '{{completion_date}}': 'certificates.inspector.key.completionDate',
  '{{final_grade}}': 'certificates.inspector.key.finalGrade',
  '{{final_letter}}': 'certificates.inspector.key.finalLetter',
  '{{final_predicate}}': 'certificates.inspector.key.finalPredicate',
  '{{certificate_code}}': 'certificates.inspector.key.code',
  '{{qr_code}}': 'certificates.inspector.key.qr',
  custom_text: 'certificates.inspector.key.text',
}

export const TEMPLATE_ERROR_LABELS: Readonly<Record<TemplateErrorKey, TranslationKey>> = {
  titleTooLong: 'certificates.validation.titleTooLong',
  prefixInvalid: 'certificates.validation.prefixInvalid',
  tooManyElements: 'certificates.validation.tooManyElements',
  textRequired: 'certificates.validation.textRequired',
  textTooLong: 'certificates.validation.textTooLong',
  colorInvalid: 'certificates.validation.colorInvalid',
  positionInvalid: 'certificates.validation.positionInvalid',
  fontSizeInvalid: 'certificates.validation.fontSizeInvalid',
  transcriptTitleTooLong: 'certificates.validation.transcriptTitleTooLong',
  tooManyBands: 'certificates.validation.tooManyBands',
  bandScoreInvalid: 'certificates.validation.bandScoreInvalid',
  bandScoreTaken: 'certificates.validation.bandScoreTaken',
  bandBlank: 'certificates.validation.bandBlank',
  letterTooLong: 'certificates.validation.letterTooLong',
  predicateTooLong: 'certificates.validation.predicateTooLong',
}

export const BACKGROUND_FILE_ERROR_LABELS: Readonly<
  Record<BackgroundFileErrorKey, TranslationKey>
> = {
  type: 'certificates.editor.backgroundFile.type',
  size: 'certificates.editor.backgroundFile.size',
  empty: 'certificates.editor.backgroundFile.empty',
}

/** What the editor calls an element: its label, else the start of its text, else its kind. */
export function elementName(element: CertificateElement, t: Translate): string {
  const label = element.label?.trim() ?? ''
  if (label !== '') {
    return label
  }
  const text = element.key === 'custom_text' ? (element.static_text?.trim() ?? '') : ''
  return text !== '' ? text.slice(0, 40) : t(ELEMENT_KEY_LABELS[element.key])
}

export interface SampleValues {
  readonly courseTitle: string
  readonly date: string
  /** The band of the sample grade, or null if the scale has none for it. */
  readonly band: CertificateGradeBand | null
}

/** What the canvas shows for an element, with the sample values of the PDF preview. */
export function sampleText(
  element: CertificateElement,
  sample: SampleValues,
  t: Translate,
): string {
  const prefix = element.static_text ?? ''
  // Like the PDF, which prints nothing at all for an empty value.
  const graded = (value: string): string => (value === '' ? '' : prefix + value)
  switch (element.key) {
    case '{{student_name}}':
      return prefix + t('certificates.sample.studentName')
    case '{{course_title}}':
      return prefix + sample.courseTitle
    case '{{completion_date}}':
      return prefix + sample.date
    case '{{final_grade}}':
      return `${prefix}${SAMPLE_FINAL_PERCENT.toFixed(2)}%`
    case '{{final_letter}}':
      return graded(sample.band?.letter.trim() ?? '')
    case '{{final_predicate}}':
      return graded(sample.band?.predicate.trim() ?? '')
    case '{{certificate_code}}':
      return `${prefix}SAMPLE-PREVIEW`
    case 'custom_text':
      return prefix
    case '{{qr_code}}':
      return ''
  }
}
