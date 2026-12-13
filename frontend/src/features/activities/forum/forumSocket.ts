/*
 * Realtime WebSocket client for one forum room (/api/v1/ws/forums/{id}).
 * Redeems a fresh single-use ticket on every connect, retries with calm
 * exponential backoff + jitter, pauses while offline, and signals when a
 * reconnect completes so the caller can catch up on missed updates.
 */
import { API_BASE_URL, ApiError } from '../../../api/types.ts'
import { issueForumTicket } from './api.ts'
import { parseForumServerFrame, toForumSocketUrl } from './protocol.ts'
import type { ForumEventFrame } from './protocol.ts'
import type { RealtimeTicket } from './types.ts'

export type ForumConnectionState = 'connecting' | 'live' | 'reconnecting' | 'offline' | 'stopped'

export interface ForumSocketHandlers {
  readonly onState: (state: ForumConnectionState) => void
  readonly onEvent: (event: ForumEventFrame) => void
  /** Called when the socket comes back live after an interruption. */
  readonly onReconnected: () => void
}

const BASE_RETRY_MS = 1_500
const MAX_RETRY_MS = 30_000
const PING_INTERVAL_MS = 25_000
const PONG_TIMEOUT_MS = 10_000

export class ForumSocket {
  private ws: WebSocket | null = null
  private state: ForumConnectionState = 'stopped'
  private failures = 0
  private hadConnectedOnce = false
  private retryTimer: number | undefined
  private pingTimer: number | undefined
  private awaitingPongSince: number | null = null
  private generation = 0
  private running = false

  private readonly forumId: string
  private readonly handlers: ForumSocketHandlers
  private readonly getTicket: (forumId: string) => Promise<RealtimeTicket>

  constructor(
    forumId: string,
    handlers: ForumSocketHandlers,
    getTicket: (forumId: string) => Promise<RealtimeTicket> = issueForumTicket,
  ) {
    this.forumId = forumId
    this.handlers = handlers
    this.getTicket = getTicket
  }

  start(): void {
    if (this.running) {
      return
    }
    this.running = true
    this.failures = 0
    this.hadConnectedOnce = false
    void this.connect()
  }

  stop(): void {
    this.running = false
    this.abandon()
    this.setState('stopped')
  }

  reconnectNow(): void {
    if (!this.running || this.state === 'live' || this.state === 'connecting') {
      return
    }
    this.failures = 0
    this.abandon()
    void this.connect()
  }

  goOffline(): void {
    if (!this.running) {
      return
    }
    this.abandon()
    this.setState('offline')
  }

  private setState(next: ForumConnectionState): void {
    if (this.state !== next) {
      this.state = next
      this.handlers.onState(next)
    }
  }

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
        // Ignore errors when closing an unopened socket.
      }
    }
  }

  private async connect(): Promise<void> {
    const generation = ++this.generation
    if (typeof navigator !== 'undefined' && !navigator.onLine) {
      this.setState('offline')
      return
    }
    this.setState(this.hadConnectedOnce || this.failures > 0 ? 'reconnecting' : 'connecting')

    let ticket: RealtimeTicket
    try {
      ticket = await this.getTicket(this.forumId)
    } catch (error: unknown) {
      if (generation !== this.generation || !this.running) {
        return
      }
      if (error instanceof ApiError && (error.status === 403 || error.status === 404)) {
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
      ws = new WebSocket(toForumSocketUrl(API_BASE_URL, ticket.path), [...ticket.subprotocols])
    } catch {
      this.scheduleRetry()
      return
    }
    this.ws = ws

    ws.onmessage = (event: MessageEvent<unknown>) => {
      if (generation !== this.generation || typeof event.data !== 'string') {
        return
      }
      let raw: unknown
      try {
        raw = JSON.parse(event.data)
      } catch {
        return
      }
      const frame = parseForumServerFrame(raw)
      if (frame === null) {
        return
      }
      if (frame.type === 'connected') {
        const reconnected = this.hadConnectedOnce
        this.hadConnectedOnce = true
        this.failures = 0
        this.setState('live')
        this.startPing()
        if (reconnected) {
          this.handlers.onReconnected()
        }
        return
      }
      if (frame.type === 'pong') {
        this.awaitingPongSince = null
        return
      }
      if (frame.type === 'error') {
        return
      }
      this.handlers.onEvent(frame)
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
      if (typeof navigator !== 'undefined' && !navigator.onLine) {
        this.setState('offline')
      } else {
        this.scheduleRetry()
      }
    }

    ws.onerror = () => undefined
  }

  private scheduleRetry(): void {
    this.setState('reconnecting')
    window.clearTimeout(this.retryTimer)
    const base = Math.min(MAX_RETRY_MS, BASE_RETRY_MS * 2 ** this.failures)
    this.failures = Math.min(this.failures + 1, 8)
    const jittered = Math.round(base * (0.8 + Math.random() * 0.4))
    this.retryTimer = window.setTimeout(() => {
      this.retryTimer = undefined
      void this.connect()
    }, jittered)
  }

  private startPing(): void {
    this.stopPing()
    this.pingTimer = window.setInterval(() => {
      if (
        this.awaitingPongSince !== null &&
        performance.now() - this.awaitingPongSince > PONG_TIMEOUT_MS
      ) {
        this.abandon()
        if (this.running) {
          this.scheduleRetry()
        }
        return
      }
      if (this.ws !== null && this.ws.readyState === WebSocket.OPEN && this.awaitingPongSince === null) {
        try {
          this.ws.send(JSON.stringify({ type: 'ping' }))
          this.awaitingPongSince = performance.now()
        } catch {
          // Close handler will recover.
        }
      }
    }, PING_INTERVAL_MS)
  }

  private stopPing(): void {
    window.clearInterval(this.pingTimer)
    this.pingTimer = undefined
    this.awaitingPongSince = null
  }
}
