/*
 * When a strict exam holds in-app navigation away from the exam page: the
 * browser's Back button, Alt+Left, a swipe back, or any link. Reloading or
 * closing the tab is the browser's own beforeunload warning instead.
 *
 * Plain functions with type-only imports, so that Node tests can load them
 * (and type-check them without the React components of the exam session).
 */
import type { AttemptStatus, ExamMode } from '../types.ts'

export interface ExamExitInput {
  readonly examMode: ExamMode | undefined
  /** The attempt's status; undefined while nothing is loaded. */
  readonly status: AttemptStatus | undefined
  readonly isPreview: boolean
  /**
   * Answering stopped on this screen before the server closed the attempt
   * (ExamState.lock is set): time expired, ended by the instructor (force
   * submit), submitted elsewhere, or closed. The exam is over for the
   * participant then.
   */
  readonly locked: boolean
}

/**
 * Whether leaving the exam page is held: only a participant's strict attempt
 * that is still in progress. Previews and finished attempts never are.
 */
export function blocksExamExit(input: ExamExitInput): boolean {
  return (
    input.examMode === 'strict' &&
    input.status === 'in_progress' &&
    !input.isPreview &&
    !input.locked
  )
}

interface PathOnly {
  readonly pathname: string
}

/**
 * Whether a navigation leaves the exam page. Moving between questions only
 * changes the query string (?soal=), and must never be held.
 */
export function leavesExamPage(current: PathOnly, next: PathOnly): boolean {
  return current.pathname !== next.pathname
}
