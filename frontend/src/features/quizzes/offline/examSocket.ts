/*
 * One attempt's live exam WebSocket, kept open across network trouble.
 *
 * Every connection redeems a fresh single-use ticket (it lives 30 seconds), so
 * a reconnect starts with POST .../ws-ticket. Failed connections retry with
 * exponential backoff and jitter; while the browser reports being offline the
 * socket waits for reconnectNow() instead of spinning.
 */
import { API_BASE_URL, ApiError } from '../../../api/types.ts'
import type { RealtimeTicket } from '../types.ts'
import { encodeClientFrame, parseServerFrame, toSocketUrl } from './protocol.ts'
import type { ClientFrame, ServerFrame } from './protocol.ts'

export type SocketState = 'idle' | 'connecting' | 'open' | 'reconnecting' | 'offline' | 'stopped'

export interface ExamSocketHandlers {
  readonly onState: (state: SocketState) => void
  /** Every understood frame, with performance.now() at arrival. */
  readonly onFrame: (frame: ServerFrame, receivedPerf: number) => void
  /** A pong answered the ping sent at sentPerf. */
  readonly onPong: (serverTimeMs: number, sentPerf: number, receivedPerf: number) => void
  /** The server refuses tickets because the attempt is closed. */
  readonly onAttemptClosed: () => void
  /** The server reports 404 because the attempt was deleted by staff. */
  readonly onAttemptDeleted?: () => void
}

const BASE_DELAY_MS = 1_000
const MAX_DELAY_MS = 30_000
const PING_INTERVAL_MS = 15_000
const PONG_TIMEOUT_MS = 10_000

export class ExamSocket {
  private ws: WebSocket | null = null
  private state: SocketState = 'idle'
  private failures = 0
  private retryTimer: number | undefined
  private pingTimer: number | undefined
  private pingSentPerf: number | null = null
  // Callbacks of an abandoned connection compare their generation and go quiet.
  private generation = 0
  private running = false

  private readonly attemptId: string
  private readonly handlers: ExamSocketHandlers
  private readonly issueTicket: (attemptId: string) => Promise<RealtimeTicket>

  constructor(
    attemptId: string,
    handlers: ExamSocketHandlers,
    issueTicket: (attemptId: string) => Promise<RealtimeTicket>,
  ) {
    this.attemptId = attemptId
    this.handlers = handlers
    this.issueTicket = issueTicket
  }

  start(): void {
    if (this.running) {
      return
    }
    this.running = true
    this.failures = 0
    this.state = 'idle'
    void this.connect()
  }

  stop(): void {
    this.running = false
    this.abandon()
    this.setState('stopped')
  }

  isOpen(): boolean {
    return this.state === 'open' && this.ws?.readyState === WebSocket.OPEN
  }

  /** Sends a frame if the socket is open; false means it was not sent. */
  send(frame: ClientFrame): boolean {
    if (!this.isOpen() || this.ws === null) {
      return false
    }
    try {
      this.ws.send(encodeClientFrame(frame))
      return true
    } catch {
      return false
    }
  }

  /** Connects at once, for instance when the browser is back online. */
  reconnectNow(): void {
    if (!this.running || this.state === 'open' || this.state === 'connecting') {
      return
    }
    this.failures = 0
    this.abandon()
    void this.connect()
  }

  /** The network is gone: drop the connection and wait for reconnectNow(). */
  goOffline(): void {
    if (!this.running) {
      return
    }
    this.abandon()
    this.setState('offline')
  }

  private setState(state: SocketState): void {
    if (this.state !== state) {
      this.state = state
      this.handlers.onState(state)
    }
  }

  /** Forgets the current connection and any pending retry. */
  private abandon(): void {
    this.generation += 1
    window.clearTimeout(this.retryTimer)
    this.retryTimer = undefined
    this.stopPing()
    const ws = this.ws
    this.ws = null
    if (ws !== null) {
      ws.onopen = null
      ws.onmessage = null
      ws.onclose = null
      ws.onerror = null
      try {
        ws.close(1000, 'client closing')
      } catch {
        // Closing a socket that never opened can throw; it is gone either way.
      }
    }
  }

  private async connect(): Promise<void> {
    const generation = ++this.generation
    if (!navigator.onLine) {
      this.setState('offline')
      return
    }
    this.setState(this.failures === 0 && this.state === 'idle' ? 'connecting' : 'reconnecting')

    let ticket: RealtimeTicket
    try {
      ticket = await this.issueTicket(this.attemptId)
    } catch (error: unknown) {
      if (generation !== this.generation || !this.running) {
        return
      }
      if (error instanceof ApiError && error.status === 409) {
        this.running = false
        this.setState('stopped')
        this.handlers.onAttemptClosed()
        return
      }
      if (error instanceof ApiError && error.status === 404) {
        this.running = false
        this.setState('stopped')
        this.handlers.onAttemptDeleted?.()
        return
      }
      if (error instanceof ApiError && error.status === 403) {
        this.running = false
        this.setState('stopped')
        return
      }
      this.scheduleRetry()
      return
    }
    if (generation !== this.generation || !this.running) {
      return
    }

    let ws: WebSocket
    try {
      ws = new WebSocket(toSocketUrl(API_BASE_URL, ticket.path), [...ticket.subprotocols])
    } catch {
      this.scheduleRetry()
      return
    }
    this.ws = ws

    ws.onmessage = (event: MessageEvent<unknown>) => {
      if (generation !== this.generation || typeof event.data !== 'string') {
        return
      }
      const receivedPerf = performance.now()
      let raw: unknown
      try {
        raw = JSON.parse(event.data)
      } catch {
        return
      }
      const frame = parseServerFrame(raw)
      if (frame === null) {
        return
      }
      if (frame.type === 'connected') {
        this.failures = 0
        this.setState('open')
        this.startPing()
      } else if (frame.type === 'pong' && this.pingSentPerf !== null) {
        if (frame.serverTimeMs !== null) {
          this.handlers.onPong(frame.serverTimeMs, this.pingSentPerf, receivedPerf)
        }
        this.pingSentPerf = null
      }
      this.handlers.onFrame(frame, receivedPerf)
    }
    ws.onclose = () => {
      if (generation !== this.generation) {
        return
      }
      this.ws = null
      this.stopPing()
      if (!this.running) {
        return
      }
      if (navigator.onLine) {
        this.scheduleRetry()
      } else {
        this.setState('offline')
      }
    }
    // A failed handshake also fires close, which decides what happens next.
    ws.onerror = () => undefined
  }

  private scheduleRetry(): void {
    this.setState('reconnecting')
    window.clearTimeout(this.retryTimer)
    const delay = Math.min(MAX_DELAY_MS, BASE_DELAY_MS * 2 ** this.failures)
    this.failures += 1
    const jittered = delay * (0.8 + Math.random() * 0.4)
    this.retryTimer = window.setTimeout(() => {
      this.retryTimer = undefined
      void this.connect()
    }, jittered)
  }

  private startPing(): void {
    this.stopPing()
    this.sendPing()
    this.pingTimer = window.setInterval(() => {
      if (this.pingSentPerf !== null && performance.now() - this.pingSentPerf > PONG_TIMEOUT_MS) {
        // No pong: the connection is dead even if the browser has not noticed.
        this.abandon()
        if (this.running) {
          this.scheduleRetry()
        }
        return
      }
      this.sendPing()
    }, PING_INTERVAL_MS)
  }

  private sendPing(): void {
    if (this.pingSentPerf === null && this.send({ type: 'ping' })) {
      this.pingSentPerf = performance.now()
    }
  }

  private stopPing(): void {
    window.clearInterval(this.pingTimer)
    this.pingTimer = undefined
    this.pingSentPerf = null
  }
}
