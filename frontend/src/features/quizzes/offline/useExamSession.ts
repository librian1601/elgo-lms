import { useEffect, useState, useSyncExternalStore } from 'react'
import { ExamSession } from './examSession.ts'
import type { ExamState } from './examSession.ts'

/**
 * One exam session for the life of the component. Mount it keyed by attempt:
 * the session belongs to one attempt. Start and stop are symmetric, so the
 * double effects of StrictMode stop and restart it cleanly.
 */
export function useExamSession(
  attemptId: string,
  quizId: string,
): { readonly session: ExamSession; readonly state: ExamState } {
  const [session] = useState(() => new ExamSession(attemptId, quizId))
  const state = useSyncExternalStore(session.subscribe, session.getState, session.getState)

  useEffect(() => {
    session.start()
    return () => session.stop()
  }, [session])

  return { session, state }
}
