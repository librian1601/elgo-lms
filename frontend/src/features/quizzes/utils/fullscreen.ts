/*
 * Fullscreen for strict exams. The gate is plain logic; the browser calls take
 * the document as a parameter, so that Node tests can pass a stand-in.
 *
 * Fullscreen is a deterrent, not a security boundary: a participant can always
 * leave it, and then the exam page covers the questions until they return.
 */
import type { ExamMode } from '../types.ts'

/** What the exam page shows for fullscreen. */
export type FullscreenGate =
  /** Not a strict exam, a preview, or the attempt is over: no fullscreen. */
  | 'off'
  /** Strict, and in fullscreen: the exam is shown. */
  | 'satisfied'
  /** Strict, out of fullscreen: the questions are covered until it is back. */
  | 'required'
  /** Strict, but this browser cannot go fullscreen: a warning, never a lock. */
  | 'unsupported'

export interface FullscreenGateInput {
  readonly strict: boolean
  /** The attempt is open on this screen. */
  readonly active: boolean
  readonly supported: boolean
  readonly fullscreen: boolean
  /** The browser refused a request the participant made: do not lock them in. */
  readonly refused: boolean
}

interface AttemptMode {
  readonly exam_mode?: ExamMode
  readonly is_preview?: boolean
}

/** Strict rules apply to participants; a teacher's preview is never locked in. */
export function isStrictExam(attempt: AttemptMode): boolean {
  return attempt.exam_mode === 'strict' && attempt.is_preview !== true
}

export function fullscreenGate(input: FullscreenGateInput): FullscreenGate {
  if (!input.strict || !input.active) {
    return 'off'
  }
  if (input.fullscreen) {
    return 'satisfied'
  }
  return input.supported && !input.refused ? 'required' : 'unsupported'
}

/** The part of Document the fullscreen calls use. */
export interface FullscreenDocument {
  readonly fullscreenEnabled?: boolean
  readonly fullscreenElement?: Element | null
  readonly documentElement: { readonly requestFullscreen?: (options?: FullscreenOptions) => Promise<void> }
  readonly exitFullscreen?: () => Promise<void>
}

function currentDocument(): FullscreenDocument | null {
  return typeof document === 'undefined' ? null : document
}

/** Whether this browser lets the page go fullscreen (iPhone Safari does not). */
export function fullscreenSupported(doc: FullscreenDocument | null = currentDocument()): boolean {
  return (
    doc !== null &&
    doc.fullscreenEnabled === true &&
    typeof doc.documentElement.requestFullscreen === 'function'
  )
}

export function isFullscreen(doc: FullscreenDocument | null = currentDocument()): boolean {
  return (doc?.fullscreenElement ?? null) !== null
}

/**
 * Asks for fullscreen. Call it straight from a click handler: browsers grant
 * fullscreen only to a user gesture. Never throws; false when refused or
 * unsupported.
 */
export async function enterFullscreen(
  doc: FullscreenDocument | null = currentDocument(),
): Promise<boolean> {
  if (doc === null || isFullscreen(doc)) {
    return doc !== null
  }
  const request = doc.documentElement.requestFullscreen
  if (!fullscreenSupported(doc) || request === undefined) {
    return false
  }
  try {
    await request.call(doc.documentElement, { navigationUI: 'hide' })
    return true
  } catch {
    return false
  }
}

/** Leaves fullscreen if the page is in it. Never throws. */
export async function exitFullscreen(
  doc: FullscreenDocument | null = currentDocument(),
): Promise<void> {
  if (doc === null || !isFullscreen(doc) || typeof doc.exitFullscreen !== 'function') {
    return
  }
  try {
    await doc.exitFullscreen()
  } catch {
    // Already left, or the browser refused: nothing else to do.
  }
}
