/*
 * Local storage of exam sessions, in plain IndexedDB (database elgo-lms-exam-v1).
 *
 * - snapshots: the attempt as last read from the server (questions without
 *   answer keys), so that a reload or a dropped connection resumes at once.
 * - answers: one record per (attemptId, questionId), written before anything
 *   is sent, holding the answer, its seq and how much of it the server has.
 * - flags (since version 2): one record per attemptId with the questions the
 *   participant marked "ragu-ragu". They never leave the device.
 *
 * Version 2 only adds the flags store: the upgrade keeps the snapshots and the
 * answers of an exam in progress as they are.
 *
 * Nothing here is a credential: tokens and tickets are never stored. Records are
 * checked when read, since another version of the app may have written them.
 */
import { isRecord } from '../../../api/types.ts'
import { isAnswerPayload, isAttempt } from '../guards.ts'
import type { AnswerPayload, Attempt } from '../types.ts'
import { parseFlagRecord } from '../utils/examFlags.ts'
import type { FlagRecord } from '../utils/examFlags.ts'
import { MemoryExamStore } from './memoryExamStore.ts'

export const EXAM_DB_NAME = 'elgo-lms-exam-v1'
const DB_VERSION = 2
const SNAPSHOTS = 'snapshots'
const ANSWERS = 'answers'
const FLAGS = 'flags'
const BY_ATTEMPT = 'byAttempt'

export type AnswerStatus = 'pending' | 'syncing' | 'synced'

export interface AnswerRecord {
  readonly attemptId: string
  readonly questionId: string
  /** Rises with every change of this answer; never reused. */
  readonly seq: number
  readonly answerPayload: AnswerPayload
  /** Local wall-clock time of the change, for display only. */
  readonly updatedAt: number
  /** The highest seq the server confirmed. */
  readonly syncedSeq: number
  readonly status: AnswerStatus
  /** Set when the server refused this seq; it is not retried until the answer changes. */
  readonly rejected?: string
}

export interface AttemptSnapshot {
  readonly attemptId: string
  readonly quizId: string
  readonly quizTitle: string | null
  readonly attempt: Attempt
  /** Server clock minus this device's clock when the snapshot was taken. */
  readonly offsetMs: number
  readonly storedAt: number
}

export interface StoredAttempt {
  readonly snapshot: AttemptSnapshot | null
  readonly answers: readonly AnswerRecord[]
  /** Question ids marked "ragu-ragu". */
  readonly flags: readonly string[]
}

export interface ExamStore {
  /** False when IndexedDB is unavailable and answers live in memory only. */
  readonly persistent: boolean
  load(attemptId: string): Promise<StoredAttempt>
  saveSnapshot(snapshot: AttemptSnapshot): Promise<void>
  saveAnswers(records: readonly AnswerRecord[]): Promise<void>
  /** Replaces the "ragu-ragu" marks of an attempt. */
  saveFlags(attemptId: string, questionIds: readonly string[]): Promise<void>
  /** Forgets everything about an attempt that is over, its marks included. */
  clear(attemptId: string): Promise<void>
}

const ANSWER_STATUSES: ReadonlySet<string> = new Set<AnswerStatus>(['pending', 'syncing', 'synced'])

function parseAnswerRecord(value: unknown): AnswerRecord | null {
  if (
    !isRecord(value) ||
    typeof value['attemptId'] !== 'string' ||
    typeof value['questionId'] !== 'string' ||
    typeof value['seq'] !== 'number' ||
    typeof value['syncedSeq'] !== 'number' ||
    typeof value['updatedAt'] !== 'number' ||
    typeof value['status'] !== 'string' ||
    !ANSWER_STATUSES.has(value['status']) ||
    !isAnswerPayload(value['answerPayload'])
  ) {
    return null
  }
  const rejected = value['rejected']
  return {
    attemptId: value['attemptId'],
    questionId: value['questionId'],
    seq: value['seq'],
    answerPayload: value['answerPayload'],
    updatedAt: value['updatedAt'],
    syncedSeq: value['syncedSeq'],
    // A record left 'syncing' by a closed tab was never confirmed.
    status: value['status'] === 'synced' ? 'synced' : 'pending',
    ...(typeof rejected === 'string' ? { rejected } : {}),
  }
}

/**
 * Snapshots written by earlier versions: before quizzes had an exam mode they
 * are of standard exams, and before sub-tests they have none.
 */
function withLaterFields(attempt: unknown): unknown {
  return isRecord(attempt)
    ? {
        exam_mode: 'standard',
        mix_sections: false,
        sections: [],
        section_scores: [],
        passed: null,
        ...attempt,
      }
    : attempt
}

function parseSnapshot(value: unknown): AttemptSnapshot | null {
  if (!isRecord(value)) {
    return null
  }
  const attempt = withLaterFields(value['attempt'])
  if (
    typeof value['attemptId'] !== 'string' ||
    typeof value['quizId'] !== 'string' ||
    typeof value['offsetMs'] !== 'number' ||
    typeof value['storedAt'] !== 'number' ||
    !isAttempt(attempt)
  ) {
    return null
  }
  const title = value['quizTitle']
  return {
    attemptId: value['attemptId'],
    quizId: value['quizId'],
    quizTitle: typeof title === 'string' ? title : null,
    attempt,
    offsetMs: value['offsetMs'],
    storedAt: value['storedAt'],
  }
}

function settle<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error ?? new Error('IndexedDB request failed'))
  })
}

function completion(transaction: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    transaction.oncomplete = () => resolve()
    transaction.onerror = () => reject(transaction.error ?? new Error('IndexedDB transaction failed'))
    transaction.onabort = () => reject(transaction.error ?? new Error('IndexedDB transaction aborted'))
  })
}

let opening: Promise<IDBDatabase> | null = null

function openDatabase(): Promise<IDBDatabase> {
  if (opening !== null) {
    return opening
  }
  const pending = new Promise<IDBDatabase>((resolve, reject) => {
    if (typeof indexedDB === 'undefined') {
      reject(new Error('IndexedDB is not available'))
      return
    }
    const request = indexedDB.open(EXAM_DB_NAME, DB_VERSION)
    // Each store is created only when missing: an upgrade never drops data.
    request.onupgradeneeded = () => {
      const db = request.result
      if (!db.objectStoreNames.contains(SNAPSHOTS)) {
        db.createObjectStore(SNAPSHOTS, { keyPath: 'attemptId' })
      }
      if (!db.objectStoreNames.contains(ANSWERS)) {
        db.createObjectStore(ANSWERS, { keyPath: ['attemptId', 'questionId'] }).createIndex(
          BY_ATTEMPT,
          'attemptId',
        )
      }
      if (!db.objectStoreNames.contains(FLAGS)) {
        db.createObjectStore(FLAGS, { keyPath: 'attemptId' })
      }
    }
    request.onsuccess = () => {
      const db = request.result
      // A newer version in another tab wants the database: let it upgrade.
      db.onversionchange = () => {
        db.close()
        opening = null
      }
      resolve(db)
    }
    request.onerror = () => reject(request.error ?? new Error('IndexedDB could not be opened'))
    request.onblocked = () => reject(new Error('IndexedDB is blocked by another tab'))
  })
  opening = pending
  pending.catch(() => {
    opening = null
  })
  return pending
}

class IndexedDbExamStore implements ExamStore {
  readonly persistent = true
  private readonly db: IDBDatabase

  constructor(db: IDBDatabase) {
    this.db = db
  }

  async load(attemptId: string): Promise<StoredAttempt> {
    const transaction = this.db.transaction([SNAPSHOTS, ANSWERS, FLAGS], 'readonly')
    const [snapshot, answers, flags] = await Promise.all([
      settle(transaction.objectStore(SNAPSHOTS).get(attemptId)),
      settle(transaction.objectStore(ANSWERS).index(BY_ATTEMPT).getAll(IDBKeyRange.only(attemptId))),
      settle(transaction.objectStore(FLAGS).get(attemptId)),
    ])
    return {
      snapshot: parseSnapshot(snapshot),
      answers: answers.map(parseAnswerRecord).filter((record) => record !== null),
      flags: [...parseFlagRecord(flags, attemptId)],
    }
  }

  async saveSnapshot(snapshot: AttemptSnapshot): Promise<void> {
    const transaction = this.db.transaction(SNAPSHOTS, 'readwrite')
    transaction.objectStore(SNAPSHOTS).put(snapshot)
    await completion(transaction)
  }

  async saveAnswers(records: readonly AnswerRecord[]): Promise<void> {
    if (records.length === 0) {
      return
    }
    const transaction = this.db.transaction(ANSWERS, 'readwrite')
    const store = transaction.objectStore(ANSWERS)
    for (const record of records) {
      store.put(record)
    }
    await completion(transaction)
  }

  async saveFlags(attemptId: string, questionIds: readonly string[]): Promise<void> {
    const transaction = this.db.transaction(FLAGS, 'readwrite')
    const store = transaction.objectStore(FLAGS)
    if (questionIds.length === 0) {
      store.delete(attemptId)
    } else {
      const record: FlagRecord = { attemptId, questionIds: [...questionIds], updatedAt: Date.now() }
      store.put(record)
    }
    await completion(transaction)
  }

  async clear(attemptId: string): Promise<void> {
    const transaction = this.db.transaction([SNAPSHOTS, ANSWERS, FLAGS], 'readwrite')
    transaction.objectStore(SNAPSHOTS).delete(attemptId)
    transaction.objectStore(FLAGS).delete(attemptId)
    transaction
      .objectStore(ANSWERS)
      .delete(IDBKeyRange.bound([attemptId, ''], [attemptId, '￿']))
    await completion(transaction)
  }
}

let fallback: MemoryExamStore | null = null

/** The IndexedDB store, or an in-memory one where IndexedDB cannot be used. */
export async function openExamStore(): Promise<ExamStore> {
  try {
    return new IndexedDbExamStore(await openDatabase())
  } catch {
    fallback ??= new MemoryExamStore()
    return fallback
  }
}

/** Drops this device's copy of an attempt that no longer exists, such as a discarded preview. */
export async function forgetLocalAttempt(attemptId: string): Promise<void> {
  try {
    const store = await openExamStore()
    await store.clear(attemptId)
  } catch {
    // A leftover copy is harmless: opening the attempt again finds it gone on the server.
  }
}
