/*
 * The engine of one exam attempt: local persistence, dual-transport sync, the
 * server-held timer and the signals that end an exam. It is plain TypeScript;
 * React reads it through useExamSession.
 *
 * Every change of an answer:
 *   1. gets the next seq of its question and is written to IndexedDB at once;
 *   2. is sent after a 500 ms pause (at most 3 s while typing goes on): as an
 *      `autosave` frame when the WebSocket is open, otherwise in an HTTP batch;
 *   3. counts as saved only when the server confirms it: an `autosave.ack`, or a
 *      `saved` entry of the HTTP result. Confirmations carry the stored seq,
 *      which may be newer than ours (another tab); the queue keeps every answer
 *      whose seq is above the confirmed one.
 * A generic `error` frame never drops an answer: what was in flight goes back to
 * the queue and is retried over HTTP, whose answer is per question.
 *
 * "Ragu-ragu" marks are local only: kept in IndexedDB next to the answers, so
 * that they survive a reload or a lost connection, and forgotten with them
 * when the attempt is over.
 */
import { ApiError } from '../../../api/types.ts'
import * as api from '../api.ts'
import type { AnswerInput, AnswerPayload, Attempt } from '../types.ts'
import { pruneFlags, sameFlags, toggleFlag } from '../utils/examFlags.ts'
import { isFinalStatus } from '../utils/format.ts'
import { openExamStore } from './examDb.ts'
import type { AnswerRecord, AnswerStatus, ExamStore, StoredAttempt } from './examDb.ts'
import { ExamSocket } from './examSocket.ts'
import type { SocketState } from './examSocket.ts'
import { attemptRoom } from './protocol.ts'
import type { ServerFrame } from './protocol.ts'
import { ServerClock } from './serverClock.ts'

export type SessionPhase = 'loading' | 'active' | 'final' | 'failed'

/** Why answering stopped before the student submitted from this tab. */
export type LockReason = 'time_expired' | 'instructor' | 'submitted' | 'closed' | 'deleted'

/** Shown calmly when a proctor extends the learner's active deadline. */
export interface TimeExtensionNotice {
  readonly deltaMinutes: number
  readonly deadlineMs: number
  readonly at: number
}

export interface ExamState {
  readonly phase: SessionPhase
  /** The server's attempt; while active it may come from the local snapshot. */
  readonly attempt: Attempt | null
  readonly quizTitle: string | null
  /** The local answers by question id. */
  readonly answers: ReadonlyMap<string, AnswerRecord>
  /** Question ids the participant marked "ragu-ragu", kept on this device only. */
  readonly flagged: ReadonlySet<string>
  readonly socket: SocketState
  /** False while the browser is offline or requests fail to reach the server. */
  readonly online: boolean
  /** Answers changed locally that the server has not confirmed (refused ones excluded). */
  readonly unsynced: number
  /** Answers the server refused; they wait for the student to change them. */
  readonly rejected: number
  /** Whether answers are on their way right now. */
  readonly syncing: boolean
  /** The authoritative deadline, in server epoch milliseconds. */
  readonly deadlineMs: number | null
  readonly timeExtended: TimeExtensionNotice | null
  readonly lock: LockReason | null
  readonly submitting: boolean
  /** True until the server answered: the screen shows the local snapshot. */
  readonly fromCache: boolean
  /** False when answers cannot be kept on this device. */
  readonly persistent: boolean
  readonly loadError: unknown
  /** When the server last confirmed an answer, on this device's clock. */
  readonly lastSavedAt: number | null
}

/** Submitting needs every answer on the server first. */
export class SubmitBlockedError extends Error {
  readonly unsynced: number

  constructor(unsynced: number) {
    super(`${unsynced} answers are not on the server yet`)
    this.name = 'SubmitBlockedError'
    this.unsynced = unsynced
  }
}

const DEBOUNCE_MS = 500
const MAX_WAIT_MS = 3_000
const ACK_TIMEOUT_MS = 8_000
const HTTP_BATCH = 100
const RETRY_BASE_MS = 2_000
const RETRY_MAX_MS = 30_000
// The server takes answers 3 s past the deadline and sweeps every 5 s after.
const CLOSE_POLL_FIRST_MS = 4_000
const CLOSE_POLL_MS = 2_500
const CLOSE_POLL_SLOW_MS = 15_000
const CLOSE_POLL_FAST_TRIES = 24
const EXPIRY_CHECK_MS = 1_000
const SNAPSHOT_UNCERTAINTY_MS = 5_000

interface InFlight {
  readonly seq: number
  readonly via: 'ws' | 'http'
  readonly sentPerf: number
}

const viaSocket = (sending: InFlight): boolean => sending.via === 'ws'
const viaHttp = (sending: InFlight): boolean => sending.via === 'http'

const INITIAL_STATE: ExamState = {
  phase: 'loading',
  attempt: null,
  quizTitle: null,
  answers: new Map(),
  flagged: new Set(),
  socket: 'idle',
  online: true,
  unsynced: 0,
  rejected: 0,
  syncing: false,
  deadlineMs: null,
  timeExtended: null,
  lock: null,
  submitting: false,
  fromCache: false,
  persistent: true,
  loadError: null,
  lastSavedAt: null,
}

function parseTime(value: string | undefined): number | null {
  if (value === undefined) {
    return null
  }
  const parsed = Date.parse(value)
  return Number.isNaN(parsed) ? null : parsed
}

function withoutRejection(record: AnswerRecord): AnswerRecord {
  if (record.rejected === undefined) {
    return record
  }
  return {
    attemptId: record.attemptId,
    questionId: record.questionId,
    seq: record.seq,
    answerPayload: record.answerPayload,
    updatedAt: record.updatedAt,
    syncedSeq: record.syncedSeq,
    status: record.status,
  }
}

// How much a lock reason says: a precise one from the server replaces a guess.
const LOCK_RANK: Readonly<Record<LockReason, number>> = {
  closed: 0,
  time_expired: 1,
  instructor: 2,
  submitted: 2,
  deleted: 3,
}

function toInput(record: AnswerRecord): AnswerInput {
  return { question_id: record.questionId, seq: record.seq, answer_payload: record.answerPayload }
}

function rejectionMessage(error: ApiError): string {
  const detail = error.details?.['answer_payload'] ?? error.details?.['question_id']
  return detail ?? error.message
}

export class ExamSession {
  readonly attemptId: string
  readonly quizId: string
  private state: ExamState
  private readonly listeners = new Set<() => void>()
  private readonly clock = new ServerClock()
  private readonly room: string

  private store: ExamStore | null = null
  private records = new Map<string, AnswerRecord>()
  private flags: ReadonlySet<string> = new Set()
  private readonly inflight = new Map<string, InFlight>()
  private socket: ExamSocket | null = null
  private running = false
  // Async work of an earlier start() compares its token and gives up.
  private runToken = 0
  private writeChain: Promise<void> = Promise.resolve()
  private httpChain: Promise<boolean> = Promise.resolve(true)
  private httpFailures = 0
  private closePolls = 0
  private ownSubmission = false

  private debounceTimer: number | undefined
  private maxWaitTimer: number | undefined
  private ackTimer: number | undefined
  private retryTimer: number | undefined
  private expiryTimer: number | undefined
  private closeTimer: number | undefined

  constructor(attemptId: string, quizId: string) {
    this.attemptId = attemptId
    this.quizId = quizId
    this.room = attemptRoom(attemptId)
    this.state = { ...INITIAL_STATE, online: navigator.onLine }
  }

  // React binding

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  readonly getState = (): ExamState => this.state

  /** The server's current time, in epoch milliseconds. */
  readonly serverNow = (): number => this.clock.now()

  // Lifecycle

  start(): void {
    if (this.running) {
      return
    }
    this.running = true
    const token = ++this.runToken
    window.addEventListener('online', this.handleOnline)
    window.addEventListener('offline', this.handleOffline)
    document.addEventListener('visibilitychange', this.handleVisibility)
    void this.load(token)
  }

  stop(): void {
    if (!this.running) {
      return
    }
    this.running = false
    this.runToken += 1
    window.removeEventListener('online', this.handleOnline)
    window.removeEventListener('offline', this.handleOffline)
    document.removeEventListener('visibilitychange', this.handleVisibility)
    for (const timer of [this.debounceTimer, this.maxWaitTimer, this.ackTimer, this.retryTimer]) {
      window.clearTimeout(timer)
    }
    window.clearTimeout(this.expiryTimer)
    window.clearTimeout(this.closeTimer)
    this.debounceTimer = this.maxWaitTimer = this.ackTimer = this.retryTimer = undefined
    this.expiryTimer = this.closeTimer = undefined
    this.socket?.stop()
    this.socket = null
    this.returnInFlight()
  }

  /** Loads again after a failed first load. */
  retry(): void {
    if (this.running && this.state.phase === 'failed') {
      void this.load(this.runToken)
    }
  }

  setQuizTitle(title: string): void {
    if (this.state.quizTitle === title) {
      return
    }
    this.update({ quizTitle: title })
    const attempt = this.state.attempt
    if (this.state.phase === 'active' && attempt !== null && !this.state.fromCache) {
      void this.saveSnapshot(attempt)
    }
  }

  dismissTimeExtended(): void {
    if (this.state.timeExtended !== null) {
      this.update({ timeExtended: null })
    }
  }

  // Answering and submitting

  canAnswer(): boolean {
    return this.state.phase === 'active' && this.state.lock === null && !this.state.submitting
  }

  setAnswer(questionId: string, answerPayload: AnswerPayload): void {
    if (!this.canAnswer()) {
      return
    }
    const current = this.records.get(questionId)
    const record: AnswerRecord = {
      attemptId: this.attemptId,
      questionId,
      seq: (current?.seq ?? 0) + 1,
      answerPayload,
      updatedAt: Date.now(),
      syncedSeq: current?.syncedSeq ?? 0,
      status: 'pending',
    }
    this.records.set(questionId, record)
    this.persist([record])
    this.publish()
    this.scheduleFlush()
  }

  /** Marks a question "ragu-ragu", or takes the mark away. */
  toggleFlag(questionId: string): void {
    const attempt = this.state.attempt
    if (
      !this.canAnswer() ||
      attempt === null ||
      !attempt.questions.some((question) => question.question_id === questionId)
    ) {
      return
    }
    this.setFlags(toggleFlag(this.flags, questionId))
  }

  /**
   * Sends every answer still on this device, then submits. Throws
   * SubmitBlockedError, leaving the exam open, if answers could not be sent.
   */
  async submit(): Promise<void> {
    if (!this.canAnswer()) {
      return
    }
    const token = this.runToken
    this.ownSubmission = true
    this.update({ submitting: true })
    try {
      this.clearFlushTimers()
      await this.writeChain
      // Answers in flight on the socket are sent again over HTTP, whose result
      // can be awaited; a seq the server already has is ignored there.
      this.returnInFlight(viaSocket)
      await this.flushHttp()
      if (token !== this.runToken || this.state.lock !== null || this.state.phase !== 'active') {
        return
      }
      const left = this.dueRecords().length
      if (left > 0) {
        throw new SubmitBlockedError(left)
      }
      const attempt = await api.submitQuizAttempt(this.attemptId)
      if (token === this.runToken) {
        await this.finish(attempt)
      }
    } catch (error: unknown) {
      if (error instanceof ApiError && error.status === 404) {
        void this.deletedByServer()
        return
      }
      if (error instanceof ApiError && error.status === 409) {
        this.closedByServer()
        return
      }
      throw error
    } finally {
      if (this.state.phase !== 'final') {
        this.ownSubmission = false
        this.update({ submitting: false })
      }
    }
  }

  // Loading

  private async load(token: number): Promise<void> {
    this.update({ phase: 'loading', loadError: null })
    const store = await openExamStore()
    if (token !== this.runToken) {
      return
    }
    this.store = store
    let cached: StoredAttempt = { snapshot: null, answers: [], flags: [] }
    try {
      cached = await store.load(this.attemptId)
    } catch {
      // An unreadable cache is replaced by what the server says.
    }
    if (token !== this.runToken) {
      return
    }
    this.records = new Map(cached.answers.map((record) => [record.questionId, record]))
    this.flags = new Set(cached.flags)
    this.state = { ...this.state, flagged: this.flags }
    const snapshot = cached.snapshot
    if (snapshot !== null && !isFinalStatus(snapshot.attempt.status)) {
      this.clock.seedFromOffset(snapshot.offsetMs, SNAPSHOT_UNCERTAINTY_MS)
      this.update({
        phase: 'active',
        attempt: snapshot.attempt,
        quizTitle: this.state.quizTitle ?? snapshot.quizTitle,
        deadlineMs: parseTime(snapshot.attempt.deadline_at),
        fromCache: true,
        persistent: store.persistent,
      })
    } else {
      this.update({ persistent: store.persistent })
    }
    this.publish()

    const sentPerf = performance.now()
    let attempt: Attempt
    try {
      attempt = await api.getQuizAttempt(this.attemptId)
    } catch (error: unknown) {
      if (token !== this.runToken) {
        return
      }
      const refused = error instanceof ApiError && error.status >= 400 && error.status < 500
      if (this.state.phase === 'active' && !refused) {
        // Keep going from the snapshot; the socket and the queue retry by themselves.
        this.update({ online: false })
        this.beginActive()
        return
      }
      this.update({ phase: 'failed', loadError: error })
      return
    }
    if (token !== this.runToken) {
      return
    }
    const serverMs = parseTime(attempt.server_time)
    if (serverMs !== null) {
      this.clock.addRoundTrip(serverMs, sentPerf, performance.now())
    }
    await this.adopt(attempt)
  }

  /** Takes in a fresh read of the attempt. */
  private async adopt(attempt: Attempt): Promise<void> {
    if (isFinalStatus(attempt.status)) {
      await this.finish(attempt)
      return
    }
    this.reconcile(attempt)
    this.update({
      phase: 'active',
      attempt,
      fromCache: false,
      online: true,
      deadlineMs: parseTime(attempt.deadline_at),
    })
    this.publish()
    await this.saveSnapshot(attempt)
    this.beginActive()
  }

  /**
   * Merges the server's answers into the local ones. The higher seq wins, so a
   * local answer the server has not seen stays queued, and the local seq never
   * falls below the server's.
   */
  private reconcile(attempt: Attempt): void {
    const server = new Map(attempt.responses.map((response) => [response.question_id, response]))
    const next = new Map<string, AnswerRecord>()
    const changed: AnswerRecord[] = []

    for (const question of attempt.questions) {
      const id = question.question_id
      const remote = server.get(id)
      const remoteSeq = remote?.seq ?? 0
      const local = this.records.get(id)
      let record: AnswerRecord | undefined

      if (remote !== undefined && remoteSeq > 0 && (local === undefined || remoteSeq >= local.seq)) {
        record = {
          attemptId: this.attemptId,
          questionId: id,
          seq: remoteSeq,
          answerPayload: remote.answer_payload,
          updatedAt: local?.updatedAt ?? Date.now(),
          syncedSeq: remoteSeq,
          status: 'synced',
        }
      } else if (local !== undefined) {
        const syncedSeq = Math.max(local.syncedSeq, remoteSeq)
        record = { ...local, syncedSeq }
        record = { ...record, status: this.statusOf(record) }
      }

      if (record !== undefined) {
        next.set(id, record)
        if (record !== local) {
          changed.push(record)
        }
      }
    }
    this.records = next
    this.persist(changed)
    // Marks of questions the attempt no longer has are dropped.
    const kept = pruneFlags(this.flags, attempt.questions)
    if (!sameFlags(kept, this.flags)) {
      this.setFlags(kept)
    }
  }

  private beginActive(): void {
    if (!this.running) {
      return
    }
    if (this.socket === null) {
      this.socket = new ExamSocket(
        this.attemptId,
        {
          onState: this.handleSocketState,
          onFrame: this.handleFrame,
          onPong: (serverMs, sentPerf, receivedPerf) =>
            this.clock.addRoundTrip(serverMs, sentPerf, receivedPerf),
          onAttemptClosed: () => this.closedByServer(),
          onAttemptDeleted: () => {
            void this.deletedByServer()
          },
        },
        api.issueQuizAttemptTicket,
      )
      this.socket.start()
    }
    this.watchDeadline()
    this.scheduleFlush(0)
  }

  // The queue

  private statusOf(record: AnswerRecord): AnswerStatus {
    if (record.seq <= record.syncedSeq) {
      return 'synced'
    }
    return this.inflight.get(record.questionId)?.seq === record.seq ? 'syncing' : 'pending'
  }

  /** Answers to send: newer than what the server has, not refused, not on their way. */
  private dueRecords(): AnswerRecord[] {
    const due: AnswerRecord[] = []
    for (const record of this.records.values()) {
      if (
        record.seq > record.syncedSeq &&
        record.rejected === undefined &&
        this.inflight.get(record.questionId)?.seq !== record.seq
      ) {
        due.push(record)
      }
    }
    return due
  }

  private persist(records: readonly AnswerRecord[]): void {
    const store = this.store
    if (store === null || records.length === 0) {
      return
    }
    this.writeChain = this.writeChain
      .then(() => store.saveAnswers(records))
      .catch(() => {
        // Out of quota or storage revoked: answers still go to the server.
        this.update({ persistent: false })
      })
  }

  /** Keeps new marks in memory and on disk, then tells the screen. */
  private setFlags(flags: ReadonlySet<string>): void {
    this.flags = flags
    this.update({ flagged: flags })
    const store = this.store
    if (store === null) {
      return
    }
    const ids = [...flags]
    this.writeChain = this.writeChain
      .then(() => store.saveFlags(this.attemptId, ids))
      .catch(() => {
        // The marks only help the participant: the exam goes on without them,
        // and the answers' own warning stays about the answers.
      })
  }

  /** Updates records in memory and on disk, then tells the screen. */
  private replace(records: readonly AnswerRecord[]): void {
    for (const record of records) {
      this.records.set(record.questionId, record)
    }
    this.persist(records)
    this.publish()
  }

  private markSending(records: readonly AnswerRecord[], via: InFlight['via']): void {
    const sentPerf = performance.now()
    for (const record of records) {
      this.inflight.set(record.questionId, { seq: record.seq, via, sentPerf })
    }
    this.replace(records.map((record) => ({ ...record, status: 'syncing' })))
  }

  /** Puts answers that were on their way, all or those matching, back in the queue. */
  private returnInFlight(match: (sending: InFlight) => boolean = () => true): void {
    const returned: AnswerRecord[] = []
    for (const [questionId, sending] of [...this.inflight]) {
      if (!match(sending)) {
        continue
      }
      this.inflight.delete(questionId)
      const record = this.records.get(questionId)
      if (record !== undefined && record.status === 'syncing') {
        returned.push({ ...record, status: this.statusOf(record) })
      }
    }
    if (returned.length > 0) {
      this.replace(returned)
    } else {
      this.publish()
    }
  }

  /** The server stored seq for a question: ours, or a newer one from elsewhere. */
  private confirm(questionId: string, seq: number): void {
    const record = this.records.get(questionId)
    if (record === undefined) {
      return
    }
    const sending = this.inflight.get(questionId)
    if (sending !== undefined && sending.seq <= seq) {
      this.inflight.delete(questionId)
    }
    let next: AnswerRecord
    if (seq > record.seq) {
      // Another tab or device saved a newer answer: adopt it on the next read.
      next = { ...withoutRejection(record), seq, syncedSeq: seq, status: 'synced' }
      if (this.state.lock === null) {
        this.scheduleClosePoll(0, true)
      }
    } else {
      const synced = { ...record, syncedSeq: Math.max(record.syncedSeq, seq) }
      const cleared = synced.syncedSeq >= synced.seq ? withoutRejection(synced) : synced
      next = { ...cleared, status: this.statusOf(cleared) }
    }
    this.state = { ...this.state, lastSavedAt: Date.now() }
    this.replace([next])
    if (next.status === 'pending') {
      this.scheduleFlush()
    }
  }

  private reject(record: AnswerRecord, message: string): void {
    this.inflight.delete(record.questionId)
    const current = this.records.get(record.questionId)
    // Only the seq that was refused; a newer change deserves its own try.
    if (current !== undefined && current.seq === record.seq) {
      this.replace([{ ...current, rejected: message, status: 'pending' }])
    }
  }

  private clearFlushTimers(): void {
    window.clearTimeout(this.debounceTimer)
    window.clearTimeout(this.maxWaitTimer)
    this.debounceTimer = undefined
    this.maxWaitTimer = undefined
  }

  /** Sends after a pause in the changes, and at least every MAX_WAIT_MS. */
  private scheduleFlush(delay = DEBOUNCE_MS): void {
    if (!this.running) {
      return
    }
    window.clearTimeout(this.debounceTimer)
    this.debounceTimer = window.setTimeout(() => this.flush(), delay)
    this.maxWaitTimer ??= window.setTimeout(() => this.flush(), MAX_WAIT_MS)
  }

  private flush(): void {
    this.clearFlushTimers()
    if (!this.running || this.state.phase !== 'active') {
      return
    }
    const due = this.dueRecords()
    if (due.length === 0) {
      return
    }
    const socket = this.socket
    if (socket === null || !socket.isOpen()) {
      void this.flushHttp()
      return
    }
    const sent: AnswerRecord[] = []
    for (const record of due) {
      if (!socket.send({ type: 'autosave', room: this.room, payload: toInput(record) })) {
        break
      }
      sent.push(record)
    }
    if (sent.length > 0) {
      this.markSending(sent, 'ws')
      this.armAckTimer()
    }
    if (sent.length < due.length) {
      void this.flushHttp()
    }
  }

  /** Answers the socket took but never acknowledged go over HTTP. */
  private armAckTimer(): void {
    if (this.ackTimer !== undefined) {
      return
    }
    this.ackTimer = window.setTimeout(() => {
      this.ackTimer = undefined
      const now = performance.now()
      const late = (sending: InFlight): boolean =>
        sending.via === 'ws' && now - sending.sentPerf >= ACK_TIMEOUT_MS
      if ([...this.inflight.values()].some(late)) {
        this.returnInFlight(late)
        void this.flushHttp()
      }
      if ([...this.inflight.values()].some((sending) => sending.via === 'ws')) {
        this.armAckTimer()
      }
    }, ACK_TIMEOUT_MS)
  }

  /** One HTTP sync at a time; each run sends what is due when it starts. */
  private flushHttp(): Promise<boolean> {
    const run = this.httpChain.then(
      () => this.sendOverHttp(),
      () => this.sendOverHttp(),
    )
    this.httpChain = run
    return run
  }

  private async sendOverHttp(): Promise<boolean> {
    const token = this.runToken
    for (;;) {
      if (token !== this.runToken || this.state.phase !== 'active') {
        return false
      }
      const batch = this.dueRecords().slice(0, HTTP_BATCH)
      if (batch.length === 0) {
        return true
      }
      if (!(await this.sendBatch(batch, token))) {
        return false
      }
    }
  }

  /** Sends one batch; false stops the run (offline, closed, server trouble). */
  private async sendBatch(batch: readonly AnswerRecord[], token: number): Promise<boolean> {
    this.markSending(batch, 'http')
    const sentPerf = performance.now()
    try {
      const result = await api.saveQuizResponses(this.attemptId, {
        responses: batch.map(toInput),
      })
      if (token !== this.runToken) {
        return false
      }
      const serverMs = parseTime(result.server_time)
      if (serverMs !== null) {
        this.clock.addRoundTrip(serverMs, sentPerf, performance.now())
      }
      this.httpFailures = 0
      if (!this.state.online) {
        this.update({ online: true })
      }
      for (const saved of result.saved) {
        this.confirm(saved.question_id, saved.seq)
      }
      // Anything the result left out stays queued.
      this.returnInFlight(viaHttp)
      return true
    } catch (error: unknown) {
      if (token !== this.runToken) {
        return false
      }
      this.returnInFlight(viaHttp)
      if (error instanceof ApiError && error.status === 404) {
        void this.deletedByServer()
        return false
      }
      if (error instanceof ApiError && error.status === 409) {
        this.closedByServer()
        return false
      }
      if (error instanceof ApiError && error.status === 400) {
        // One refused answer fails its whole batch: find it by sending alone.
        if (batch.length === 1 && batch[0] !== undefined) {
          this.reject(batch[0], rejectionMessage(error))
          return true
        }
        for (const record of batch) {
          if (!(await this.sendBatch([record], token))) {
            return false
          }
        }
        return true
      }
      if (!(error instanceof ApiError)) {
        this.update({ online: false })
      }
      this.scheduleHttpRetry()
      return false
    }
  }

  private scheduleHttpRetry(): void {
    if (!this.running || this.retryTimer !== undefined) {
      return
    }
    // Offline, the online event brings the retry; no point in spinning.
    if (!navigator.onLine) {
      return
    }
    const delay = Math.min(RETRY_MAX_MS, RETRY_BASE_MS * 2 ** this.httpFailures)
    this.httpFailures += 1
    this.retryTimer = window.setTimeout(() => {
      this.retryTimer = undefined
      void this.flushHttp()
    }, delay)
  }

  // The socket

  private readonly handleSocketState = (socket: SocketState): void => {
    this.update(socket === 'open' ? { socket, online: true } : { socket })
    if (socket === 'stopped' || !this.running) {
      return
    }
    if (socket === 'open') {
      // Connected or reconnected: send everything still queued, at once.
      this.flush()
      return
    }
    // Reconnecting or offline: what the socket held goes over HTTP meanwhile.
    if (this.inflight.size > 0 || this.dueRecords().length > 0) {
      this.returnInFlight(viaSocket)
      void this.flushHttp()
    }
  }

  private readonly handleFrame = (frame: ServerFrame, receivedPerf: number): void => {
    if (frame.serverTimeMs !== null && frame.type !== 'pong') {
      this.clock.addOneWay(frame.serverTimeMs, receivedPerf)
    }
    switch (frame.type) {
      case 'timer.sync':
        if (frame.room === undefined || frame.room === this.room) {
          const previousDeadline = this.state.deadlineMs
          if (previousDeadline !== frame.deadlineAtMs) {
            const patch: Partial<ExamState> = { deadlineMs: frame.deadlineAtMs }
            if (previousDeadline !== null && frame.deadlineAtMs > previousDeadline + 1_000) {
              const deltaMinutes = Math.max(
                1,
                Math.round((frame.deadlineAtMs - previousDeadline) / 60_000),
              )
              const extended: TimeExtensionNotice = {
                deltaMinutes,
                deadlineMs: frame.deadlineAtMs,
                at: Date.now(),
              }
              const unlockExpired =
                this.state.lock === 'time_expired' && frame.deadlineAtMs > this.clock.now()
              if (unlockExpired) {
                window.clearTimeout(this.closeTimer)
                this.closeTimer = undefined
              }
              this.update({
                ...patch,
                timeExtended: extended,
                ...(unlockExpired ? { lock: null } : {}),
              })
            } else {
              this.update(patch)
            }
          }
          this.watchDeadline()
        }
        break
      case 'autosave.ack':
        this.confirm(frame.questionId, frame.seq)
        break
      case 'exam.force_submit':
        if (frame.attemptId === this.attemptId) {
          this.forcedToSubmit(frame.reason)
        }
        break
      case 'exam.attempt_deleted':
        if (frame.attemptId === this.attemptId) {
          void this.deletedByServer()
        }
        break
      case 'error':
        if (frame.code === 'attempt_closed') {
          this.closedByServer()
          break
        }
        // Not tied to one answer: keep them all, and let HTTP sort them out.
        this.returnInFlight(viaSocket)
        void this.flushHttp()
        break
      case 'connected':
      case 'pong':
        break
    }
  }

  private readonly handleOnline = (): void => {
    this.httpFailures = 0
    window.clearTimeout(this.retryTimer)
    this.retryTimer = undefined
    this.update({ online: true })
    this.socket?.reconnectNow()
    if (this.state.phase === 'active' && this.state.lock === null) {
      void this.flushHttp()
    }
    if (this.closeTimer !== undefined) {
      this.scheduleClosePoll(0)
    }
  }

  private readonly handleOffline = (): void => {
    this.update({ online: false })
    this.socket?.goOffline()
    this.returnInFlight()
  }

  private readonly handleVisibility = (): void => {
    const hidden = document.visibilityState === 'hidden'
    this.socket?.send({
      type: 'presence.event',
      room: this.room,
      payload: { event: hidden ? 'tab_hidden' : 'tab_visible' },
    })
    if (hidden) {
      // The tab may be frozen or closed next: send what is queued now.
      this.flush()
    } else {
      this.watchDeadline()
    }
  }

  // The end of the exam

  /** Checks the deadline against the server clock, about every second. */
  private watchDeadline(): void {
    window.clearTimeout(this.expiryTimer)
    this.expiryTimer = undefined
    const deadline = this.state.deadlineMs
    if (!this.running || deadline === null || this.state.phase !== 'active') {
      return
    }
    const left = deadline - this.clock.now()
    if (left <= 0) {
      this.timeExpired()
      return
    }
    this.expiryTimer = window.setTimeout(() => this.watchDeadline(), Math.min(left, EXPIRY_CHECK_MS))
  }

  private lockWith(reason: LockReason): void {
    const current = this.state.lock
    if (current === null) {
      this.closePolls = 0
      this.clearFlushTimers()
      this.update({ lock: reason })
    } else if (LOCK_RANK[reason] > LOCK_RANK[current]) {
      this.update({ lock: reason })
    }
  }

  private timeExpired(): void {
    if (this.state.lock !== null) {
      return
    }
    this.lockWith('time_expired')
    // The server still takes answers for a few seconds past the deadline.
    this.returnInFlight(viaSocket)
    void this.flushHttp()
    this.scheduleClosePoll(CLOSE_POLL_FIRST_MS)
  }

  private forcedToSubmit(reason: 'time_expired' | 'instructor' | 'submitted' | 'other'): void {
    if (reason === 'submitted' && this.ownSubmission) {
      return
    }
    if (reason === 'time_expired') {
      this.timeExpired()
      return
    }
    this.lockWith(reason === 'other' ? 'closed' : reason)
    this.scheduleClosePoll(0)
  }

  private closedByServer(): void {
    this.lockWith('closed')
    this.scheduleClosePoll(0)
  }

  /** Stops autosave, timer, and WebSocket immediately when staff deletes the attempt. */
  private async deletedByServer(): Promise<void> {
    this.clearFlushTimers()
    window.clearTimeout(this.ackTimer)
    window.clearTimeout(this.retryTimer)
    window.clearTimeout(this.expiryTimer)
    window.clearTimeout(this.closeTimer)
    this.ackTimer = this.retryTimer = this.expiryTimer = this.closeTimer = undefined
    this.socket?.stop()
    this.socket = null
    this.inflight.clear()
    this.records = new Map()
    this.flags = new Set()
    this.update({
      lock: 'deleted',
      submitting: false,
      deadlineMs: null,
      flagged: this.flags,
    })
    this.publish()
    try {
      await this.writeChain
      await this.store?.clear(this.attemptId)
    } catch {
      // Best-effort cleanup of local draft.
    }
  }

  /** Reads the attempt until the server shows it closed. */
  private scheduleClosePoll(delay: number, once = false): void {
    if (!this.running) {
      return
    }
    window.clearTimeout(this.closeTimer)
    this.closeTimer = window.setTimeout(() => {
      this.closeTimer = undefined
      void this.pollClosed(once)
    }, delay)
  }

  private async pollClosed(once: boolean): Promise<void> {
    const token = this.runToken
    try {
      const attempt = await api.getQuizAttempt(this.attemptId)
      if (token !== this.runToken) {
        return
      }
      if (isFinalStatus(attempt.status)) {
        await this.finish(attempt)
        return
      }
      if (once) {
        // A newer answer from elsewhere: take the server's answers in.
        this.reconcile(attempt)
        this.publish()
        return
      }
    } catch (error: unknown) {
      if (token !== this.runToken || once) {
        return
      }
      if (error instanceof ApiError && error.status === 404) {
        void this.deletedByServer()
        return
      }
    }
    if (this.state.lock === null) {
      return
    }
    this.closePolls += 1
    this.scheduleClosePoll(
      this.closePolls < CLOSE_POLL_FAST_TRIES ? CLOSE_POLL_MS : CLOSE_POLL_SLOW_MS,
    )
  }

  /** The attempt is over: forget the local copy and show the result. */
  private async finish(attempt: Attempt): Promise<void> {
    this.clearFlushTimers()
    window.clearTimeout(this.ackTimer)
    window.clearTimeout(this.retryTimer)
    window.clearTimeout(this.expiryTimer)
    window.clearTimeout(this.closeTimer)
    this.ackTimer = this.retryTimer = this.expiryTimer = this.closeTimer = undefined
    this.socket?.stop()
    this.socket = null
    this.inflight.clear()
    this.records = new Map()
    this.flags = new Set()
    try {
      await this.writeChain
      await this.store?.clear(this.attemptId)
    } catch {
      // The cache of a finished attempt is harmless; the next visit clears it.
    }
    this.update({
      phase: 'final',
      attempt,
      flagged: this.flags,
      submitting: false,
      fromCache: false,
      deadlineMs: null,
    })
    this.publish()
  }

  private async saveSnapshot(attempt: Attempt): Promise<void> {
    try {
      await this.store?.saveSnapshot({
        attemptId: this.attemptId,
        quizId: this.quizId,
        quizTitle: this.state.quizTitle,
        attempt,
        offsetMs: this.clock.offsetMs(),
        storedAt: Date.now(),
      })
    } catch {
      this.update({ persistent: false })
    }
  }

  // State

  private update(changes: Partial<ExamState>): void {
    this.state = { ...this.state, ...changes }
    this.notify()
  }

  /** Recomputes everything derived from the records. */
  private publish(): void {
    let unsynced = 0
    let rejected = 0
    for (const record of this.records.values()) {
      if (record.seq > record.syncedSeq) {
        if (record.rejected === undefined) {
          unsynced += 1
        } else {
          rejected += 1
        }
      }
    }
    this.state = {
      ...this.state,
      answers: new Map(this.records),
      unsynced,
      rejected,
      syncing: this.inflight.size > 0,
    }
    this.notify()
  }

  private notify(): void {
    for (const listener of this.listeners) {
      listener()
    }
  }
}
