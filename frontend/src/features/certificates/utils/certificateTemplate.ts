import type {
  CertificateElement,
  CertificateElementKey,
  CertificateFontFamily,
  CertificateLayouts,
  CertificateOrientation,
  CertificateTemplate,
  CertificateTemplateInput,
  CertificateTextAlign,
} from '../types.ts'
import { cleanTranscript, isSameTranscript, validateTranscript } from './transcript.ts'
import type { TranscriptErrorKey } from './transcript.ts'

/*
 * The limits mirror modules/certificate/elements.go, which enforces them. They
 * are repeated here so that the editor cannot produce a template the server
 * refuses.
 */
export const CERTIFICATE_ELEMENT_KEYS: readonly CertificateElementKey[] = [
  '{{student_name}}',
  '{{course_title}}',
  '{{completion_date}}',
  '{{final_grade}}',
  '{{final_letter}}',
  '{{final_predicate}}',
  '{{certificate_code}}',
  '{{qr_code}}',
  'custom_text',
]
export const CERTIFICATE_FONTS: readonly CertificateFontFamily[] = ['sans', 'sans_bold', 'mono']
export const CERTIFICATE_TEXT_ALIGNS: readonly CertificateTextAlign[] = ['left', 'center', 'right']

export const MAX_ELEMENTS = 30
export const MIN_BOX_PCT = 5
export const MAX_PCT = 100
export const MIN_FONT_SIZE = 8
export const MAX_FONT_SIZE = 72
export const MAX_TEMPLATE_TITLE_LENGTH = 200
export const MAX_STATIC_TEXT_LENGTH = 200
export const MAX_CODE_PREFIX_LENGTH = 16
export const MAX_REVOKE_REASON_LENGTH = 500
export const MAX_ISSUE_BATCH = 200
export const MAX_BACKGROUND_BYTES = 10 * 1024 * 1024
export const BACKGROUND_ACCEPT = 'image/png,image/jpeg'
/** Line height of the printed text, in font sizes. */
export const TEXT_LINE_HEIGHT = 1.25

const MM_PER_POINT = 25.4 / 72
const PAGE_SIZE_MM: Readonly<
  Record<CertificateOrientation, { readonly width: number; readonly height: number }>
> = {
  landscape: { width: 297, height: 210 },
  portrait: { width: 210, height: 297 },
}

/** Text color of elements added in the editor, as in the default layouts. */
const NEW_ELEMENT_COLOR = '#1F2933'

const HEX_COLOR = /^#[0-9A-F]{6}$/i
const CODE_PREFIX = /^[A-Z0-9]{1,16}$/i
const CERTIFICATE_CODE = /^[A-Z0-9]{1,16}-[0-9]{4}-[2-9A-HJ-NP-Z]{8}$/

export function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max)
}

/** One decimal: a tenth of a percent is 0.3 mm on A4, finer than the eye. */
export function roundPct(value: number): number {
  return Math.round(value * 10) / 10
}

/** Width divided by height, for the CSS `aspect-ratio` of the canvas. */
export function pageAspectRatio(orientation: CertificateOrientation): number {
  const { width, height } = PAGE_SIZE_MM[orientation]
  return width / height
}

/** A font size in points as a percentage of the page width, the unit of `cqw`. */
export function fontSizeToPageWidthPct(
  points: number,
  orientation: CertificateOrientation,
): number {
  return ((points * MM_PER_POINT) / PAGE_SIZE_MM[orientation].width) * 100
}

/** The height of a square, in percent of the page height, from its width. */
function squareHeightPct(widthPct: number, orientation: CertificateOrientation): number {
  return clamp(roundPct(widthPct * pageAspectRatio(orientation)), MIN_BOX_PCT, MAX_PCT)
}

/** Moves an element, keeping its whole box on the page. */
export function moveElement(
  element: CertificateElement,
  xPct: number,
  yPct: number,
): CertificateElement {
  return {
    ...element,
    x_pct: clamp(roundPct(xPct), 0, roundPct(MAX_PCT - element.width_pct)),
    y_pct: clamp(roundPct(yPct), 0, roundPct(MAX_PCT - element.height_pct)),
  }
}

/** Sets the width up to the right edge of the page. A QR code stays a square. */
export function resizeElement(
  element: CertificateElement,
  widthPct: number,
  orientation: CertificateOrientation,
): CertificateElement {
  const width = clamp(roundPct(widthPct), MIN_BOX_PCT, roundPct(MAX_PCT - element.x_pct))
  if (element.key !== '{{qr_code}}') {
    return { ...element, width_pct: width }
  }
  const height = squareHeightPct(width, orientation)
  return moveElement({ ...element, width_pct: width, height_pct: height }, element.x_pct, element.y_pct)
}

export function centerElement(element: CertificateElement): CertificateElement {
  return moveElement(element, (MAX_PCT - element.width_pct) / 2, element.y_pct)
}

export interface PageRect {
  readonly width: number
  readonly height: number
}

/** Where an element lands after the pointer moved by so many pixels. */
export function dragElement(
  origin: CertificateElement,
  deltaX: number,
  deltaY: number,
  page: PageRect,
): CertificateElement {
  if (page.width <= 0 || page.height <= 0) {
    return origin
  }
  return moveElement(
    origin,
    origin.x_pct + (deltaX / page.width) * 100,
    origin.y_pct + (deltaY / page.height) * 100,
  )
}

const NUDGE: Readonly<Record<string, readonly [number, number]>> = {
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
}

/** The element moved by an arrow key, or null for any other key. */
export function nudgeElement(
  element: CertificateElement,
  key: string,
  large: boolean,
): CertificateElement | null {
  const direction = NUDGE[key]
  if (direction === undefined) {
    return null
  }
  const step = large ? 5 : 0.5
  return moveElement(
    element,
    element.x_pct + direction[0] * step,
    element.y_pct + direction[1] * step,
  )
}

export function isHexColor(value: string): boolean {
  return HEX_COLOR.test(value)
}

/** Completes what a person typed (`1f2933`) to `#1F2933`, or null if it is no color. */
export function parseHexColor(raw: string): string | null {
  const trimmed = raw.trim()
  const color = trimmed.startsWith('#') ? trimmed : `#${trimmed}`
  return isHexColor(color) ? color.toUpperCase() : null
}

/** Reads a number typed with a decimal point or comma. */
export function parseNumberInput(raw: string): number | null {
  const normalized = raw.trim().replace(',', '.')
  if (!/^-?\d+(\.\d+)?$/.test(normalized)) {
    return null
  }
  return Number(normalized)
}

/** The part of a template that PUT and the PDF preview take. */
export function toTemplateInput(template: CertificateTemplate): CertificateTemplateInput {
  return {
    title: template.title,
    is_enabled: template.is_enabled,
    auto_issue_on_completion: template.auto_issue_on_completion,
    orientation: template.orientation,
    code_prefix: template.code_prefix,
    elements: template.elements,
    transcript_config: template.transcript_config,
  }
}

/** The draft as it is sent, without stray spaces. */
export function cleanTemplateInput(input: CertificateTemplateInput): CertificateTemplateInput {
  return {
    ...input,
    title: input.title.trim(),
    code_prefix: input.code_prefix.trim().toUpperCase(),
    transcript_config: cleanTranscript(input.transcript_config),
  }
}

function isSameElement(a: CertificateElement, b: CertificateElement): boolean {
  return (
    a.id === b.id &&
    a.key === b.key &&
    (a.label ?? '') === (b.label ?? '') &&
    (a.static_text ?? '') === (b.static_text ?? '') &&
    a.x_pct === b.x_pct &&
    a.y_pct === b.y_pct &&
    a.width_pct === b.width_pct &&
    a.height_pct === b.height_pct &&
    a.font_family === b.font_family &&
    a.font_size === b.font_size &&
    a.color.toUpperCase() === b.color.toUpperCase() &&
    a.align === b.align &&
    a.visible === b.visible
  )
}

export function isSameLayout(
  a: readonly CertificateElement[],
  b: readonly CertificateElement[],
): boolean {
  return (
    a.length === b.length &&
    a.every((element, index) => {
      const other = b[index]
      return other !== undefined && isSameElement(element, other)
    })
  )
}

export function isSameTemplate(a: CertificateTemplateInput, b: CertificateTemplateInput): boolean {
  return (
    a.title === b.title &&
    a.is_enabled === b.is_enabled &&
    a.auto_issue_on_completion === b.auto_issue_on_completion &&
    a.orientation === b.orientation &&
    a.code_prefix === b.code_prefix &&
    isSameLayout(a.elements, b.elements) &&
    isSameTranscript(a.transcript_config, b.transcript_config)
  )
}

/** The server's ready-made layout for the orientation of the draft. */
export function resetLayout(
  draft: CertificateTemplateInput,
  layouts: CertificateLayouts,
): CertificateTemplateInput {
  return { ...draft, elements: layouts[draft.orientation] }
}

/**
 * Turns the page. An untouched default layout is replaced by the default for
 * the new orientation; a layout of the teacher's own keeps its positions, and
 * only QR codes change height, because they stay square.
 */
export function changeOrientation(
  draft: CertificateTemplateInput,
  orientation: CertificateOrientation,
  layouts: CertificateLayouts,
): CertificateTemplateInput {
  if (draft.orientation === orientation) {
    return draft
  }
  if (isSameLayout(draft.elements, layouts[draft.orientation])) {
    return { ...draft, orientation, elements: layouts[orientation] }
  }
  return {
    ...draft,
    orientation,
    elements: draft.elements.map((element) =>
      element.key === '{{qr_code}}'
        ? resizeElement(element, element.width_pct, orientation)
        : element,
    ),
  }
}

const ELEMENT_ID_BASES: Readonly<Record<CertificateElementKey, string>> = {
  '{{student_name}}': 'student-name',
  '{{course_title}}': 'course-title',
  '{{completion_date}}': 'completion-date',
  '{{final_grade}}': 'final-grade',
  '{{final_letter}}': 'final-letter',
  '{{final_predicate}}': 'final-predicate',
  '{{certificate_code}}': 'certificate-code',
  '{{qr_code}}': 'qr-code',
  custom_text: 'text',
}

function uniqueElementId(base: string, elements: readonly CertificateElement[]): string {
  const taken = new Set(elements.map((element) => element.id))
  if (!taken.has(base)) {
    return base
  }
  let suffix = 2
  while (taken.has(`${base}-${suffix}`)) {
    suffix += 1
  }
  return `${base}-${suffix}`
}

/** A new element in the middle of the page; `text` fills a `custom_text` one. */
export function createElement(
  key: CertificateElementKey,
  text: string,
  elements: readonly CertificateElement[],
  orientation: CertificateOrientation,
): CertificateElement {
  const id = uniqueElementId(ELEMENT_ID_BASES[key], elements)
  const base = {
    id,
    key,
    font_size: 14,
    color: NEW_ELEMENT_COLOR,
    align: 'center',
    visible: true,
  } as const
  if (key === '{{qr_code}}') {
    const width = 12
    return {
      ...base,
      x_pct: 44,
      y_pct: 42,
      width_pct: width,
      height_pct: squareHeightPct(width, orientation),
      font_family: 'sans',
    }
  }
  return {
    ...base,
    ...(key === 'custom_text' ? { static_text: text } : {}),
    x_pct: 30,
    y_pct: 47,
    width_pct: 40,
    height_pct: 6,
    font_family: key === '{{certificate_code}}' ? 'mono' : 'sans',
  }
}

export type TemplateErrorKey =
  | 'titleTooLong'
  | 'prefixInvalid'
  | 'tooManyElements'
  | 'textRequired'
  | 'textTooLong'
  | 'colorInvalid'
  | 'positionInvalid'
  | 'fontSizeInvalid'
  | TranscriptErrorKey

/** Problems by field, named as the server names them (`elements[2].color`). */
export type TemplateErrors = Readonly<Record<string, TemplateErrorKey>>

function isWithin(value: number, min: number, max: number): boolean {
  return Number.isFinite(value) && value >= min && value <= max
}

function elementErrors(element: CertificateElement, prefix: string): Record<string, TemplateErrorKey> {
  const errors: Record<string, TemplateErrorKey> = {}
  const text = element.static_text ?? ''
  if (element.key === 'custom_text' && text.trim() === '') {
    errors[`${prefix}.static_text`] = 'textRequired'
  } else if (Array.from(text).length > MAX_STATIC_TEXT_LENGTH) {
    errors[`${prefix}.static_text`] = 'textTooLong'
  }
  if (!isHexColor(element.color)) {
    errors[`${prefix}.color`] = 'colorInvalid'
  }
  if (!isWithin(element.font_size, MIN_FONT_SIZE, MAX_FONT_SIZE)) {
    errors[`${prefix}.font_size`] = 'fontSizeInvalid'
  }
  if (!isWithin(element.x_pct, 0, MAX_PCT)) {
    errors[`${prefix}.x_pct`] = 'positionInvalid'
  }
  if (!isWithin(element.y_pct, 0, MAX_PCT)) {
    errors[`${prefix}.y_pct`] = 'positionInvalid'
  }
  if (
    !isWithin(element.width_pct, MIN_BOX_PCT, MAX_PCT) ||
    element.x_pct + element.width_pct > MAX_PCT + 0.01
  ) {
    errors[`${prefix}.width_pct`] = 'positionInvalid'
  }
  return errors
}

export function validateTemplate(input: CertificateTemplateInput): TemplateErrors {
  const errors: Record<string, TemplateErrorKey> = {}
  if (Array.from(input.title.trim()).length > MAX_TEMPLATE_TITLE_LENGTH) {
    errors['title'] = 'titleTooLong'
  }
  if (!CODE_PREFIX.test(input.code_prefix.trim())) {
    errors['code_prefix'] = 'prefixInvalid'
  }
  if (input.elements.length > MAX_ELEMENTS) {
    errors['elements'] = 'tooManyElements'
  }
  input.elements.forEach((element, index) => {
    Object.assign(errors, elementErrors(element, `elements[${index}]`))
  })
  return { ...errors, ...validateTranscript(input.transcript_config) }
}

/** The element a field such as `elements[2].color` belongs to, or null. */
export function elementIndexOfField(field: string): number | null {
  const match = /^elements\[(\d+)\]/.exec(field)
  return match?.[1] === undefined ? null : Number(match[1])
}

export type BackgroundFileErrorKey = 'type' | 'size' | 'empty'

/** A first check before the upload; the server decides by the file's content. */
export function checkBackgroundFile(file: {
  readonly type: string
  readonly size: number
}): BackgroundFileErrorKey | null {
  if (file.type !== 'image/png' && file.type !== 'image/jpeg') {
    return 'type'
  }
  if (file.size === 0) {
    return 'empty'
  }
  return file.size > MAX_BACKGROUND_BYTES ? 'size' : null
}

/**
 * The code in what a person typed or pasted: spaces and other dashes are
 * forgiven, and so is the whole address from a QR code.
 */
export function formatCertificateCode(raw: string): string {
  const pasted = /\/certificates\/verify\/([^/?#\s]+)/i.exec(raw)?.[1]
  return (pasted ?? raw)
    .replace(/[\u2010-\u2015\u2212]/g, '-')
    .replace(/[^A-Za-z0-9-]/g, '')
    .toUpperCase()
}

export function isCertificateCode(code: string): boolean {
  return CERTIFICATE_CODE.test(code)
}
