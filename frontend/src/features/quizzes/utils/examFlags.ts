/*
 * The "ragu-ragu" (unsure) marks of an exam attempt: questions a participant
 * wants to look at again before submitting. They live only on this device,
 * next to the local answers, and are never sent to the server.
 *
 * Plain functions with type-only imports, so that Node tests can load them.
 */

/** One IndexedDB record: the flagged questions of one attempt. */
export interface FlagRecord {
  readonly attemptId: string
  readonly questionIds: readonly string[]
  /** Local wall-clock time of the last change, for diagnostics only. */
  readonly updatedAt: number
}

interface HasQuestionId {
  readonly question_id: string
}

/** The marks with questionId added, or taken away when it was there. */
export function toggleFlag(flags: ReadonlySet<string>, questionId: string): ReadonlySet<string> {
  const next = new Set(flags)
  if (next.has(questionId)) {
    next.delete(questionId)
  } else {
    next.add(questionId)
  }
  return next
}

/** Keeps the marks of questions the attempt still has. */
export function pruneFlags(
  flags: ReadonlySet<string>,
  questions: readonly HasQuestionId[],
): ReadonlySet<string> {
  const ids = new Set(questions.map((question) => question.question_id))
  return new Set([...flags].filter((id) => ids.has(id)))
}

/** One-based numbers of the flagged questions, in the order the exam shows them. */
export function flaggedNumbers(
  questions: readonly HasQuestionId[],
  flags: ReadonlySet<string>,
): number[] {
  return questions.flatMap((question, index) =>
    flags.has(question.question_id) ? [index + 1] : [],
  )
}

/** The index of the first flagged question, or -1 when none is flagged. */
export function firstFlaggedIndex(
  questions: readonly HasQuestionId[],
  flags: ReadonlySet<string>,
): number {
  return questions.findIndex((question) => flags.has(question.question_id))
}

/** Whether two sets of marks hold the same questions. */
export function sameFlags(a: ReadonlySet<string>, b: ReadonlySet<string>): boolean {
  return a.size === b.size && [...a].every((id) => b.has(id))
}

/**
 * Checks a record read from IndexedDB, which another version of the app may
 * have written. Anything unexpected reads as no marks.
 */
export function parseFlagRecord(value: unknown, attemptId: string): ReadonlySet<string> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    return new Set()
  }
  const record = value as Record<string, unknown>
  const ids = record['questionIds']
  if (record['attemptId'] !== attemptId || !Array.isArray(ids)) {
    return new Set()
  }
  return new Set(ids.filter((id): id is string => typeof id === 'string' && id !== ''))
}
