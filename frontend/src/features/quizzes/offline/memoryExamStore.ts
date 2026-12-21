/*
 * The in-memory exam store, for browsers that offer no IndexedDB. It holds
 * answers, snapshots and "ragu-ragu" marks for the life of the page.
 *
 * Kept apart from examDb.ts, with type-only imports, so that Node tests can
 * load it without the browser-only API client.
 */
import type { AnswerRecord, AttemptSnapshot, ExamStore, StoredAttempt } from './examDb.ts'

export class MemoryExamStore implements ExamStore {
  readonly persistent = false
  private readonly snapshots = new Map<string, AttemptSnapshot>()
  private readonly answers = new Map<string, Map<string, AnswerRecord>>()
  private readonly flags = new Map<string, readonly string[]>()

  load(attemptId: string): Promise<StoredAttempt> {
    return Promise.resolve({
      snapshot: this.snapshots.get(attemptId) ?? null,
      answers: [...(this.answers.get(attemptId)?.values() ?? [])],
      flags: [...(this.flags.get(attemptId) ?? [])],
    })
  }

  saveSnapshot(snapshot: AttemptSnapshot): Promise<void> {
    this.snapshots.set(snapshot.attemptId, snapshot)
    return Promise.resolve()
  }

  saveAnswers(records: readonly AnswerRecord[]): Promise<void> {
    for (const record of records) {
      let byQuestion = this.answers.get(record.attemptId)
      if (byQuestion === undefined) {
        byQuestion = new Map()
        this.answers.set(record.attemptId, byQuestion)
      }
      byQuestion.set(record.questionId, record)
    }
    return Promise.resolve()
  }

  saveFlags(attemptId: string, questionIds: readonly string[]): Promise<void> {
    if (questionIds.length === 0) {
      this.flags.delete(attemptId)
    } else {
      this.flags.set(attemptId, [...questionIds])
    }
    return Promise.resolve()
  }

  clear(attemptId: string): Promise<void> {
    this.snapshots.delete(attemptId)
    this.answers.delete(attemptId)
    this.flags.delete(attemptId)
    return Promise.resolve()
  }
}
