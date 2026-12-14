import { useEffect, useRef, useState } from 'react'
import { API_BASE_URL, ApiError } from '../../../api/types.ts'
import { toSocketUrl } from '../offline/protocol.ts'
import { ServerClock } from '../offline/serverClock.ts'
import { issueQuizProctorTicket } from './api.ts'
import { parseProctorFrame } from './protocol.ts'
import type { ProctorServerFrame } from './protocol.ts'

export type ProctorSocketState = 'connecting' | 'open' | 'reconnecting' | 'offline' | 'stopped'

export interface UseProctorSocketOptions {
  readonly quizId: string
  readonly enabled: boolean
  readonly clock: ServerClock
  readonly onFrame: (frame: ProctorServerFrame) => void
  readonly onReconnect: () => void
}

const BASE_DELAY_MS = 1_000
const MAX_DELAY_MS = 30_000
const PING_INTERVAL_MS = 15_000
const PONG_TIMEOUT_MS = 10_000

/**
 * Maintains the live proctoring WebSocket for one quiz using single-use tickets
 * on the dedicated `proctor` namespace. Automatically reconnects with calm
 * exponential backoff + jitter and triggers a REST snapshot resync upon
 * reconnection.
 */
export function useProctorSocket({
  quizId,
  enabled,
  clock,
  onFrame,
  onReconnect,
}: UseProctorSocketOptions): ProctorSocketState {
  const [state, setState] = useState<ProctorSocketState>('connecting')
  const onFrameRef = useRef(onFrame)
  const onReconnectRef = useRef(onReconnect)

  useEffect(() => {
    onFrameRef.current = onFrame
    onReconnectRef.current = onReconnect
  })

  useEffect(() => {
    if (!enabled || quizId === '') {
      return
    }

    let running = true
    let generation = 0
    let failures = 0
    let hasOpenedBefore = false
    let ws: WebSocket | null = null
    let retryTimer: number | undefined
    let pingTimer: number | undefined
    let pongTimeout: number | undefined
    let pingSentPerf: number | null = null

    const clearPingTimers = (): void => {
      window.clearInterval(pingTimer)
      window.clearTimeout(pongTimeout)
      pingTimer = undefined
      pongTimeout = undefined
      pingSentPerf = null
    }

    const abandon = (): void => {
      generation += 1
      window.clearTimeout(retryTimer)
      retryTimer = undefined
      clearPingTimers()
      const current = ws
      ws = null
      if (current !== null) {
        current.onopen = null
        current.onmessage = null
        current.onclose = null
        current.onerror = null
        try {
          current.close(1000, 'proctor leaving')
        } catch {
          // Ignore closing errors on half-open sockets.
        }
      }
    }

    const scheduleReconnect = (): void => {
      if (!running) {
        return
      }
      if (!navigator.onLine) {
        setState('offline')
        return
      }
      setState('reconnecting')
      const base = Math.min(MAX_DELAY_MS, BASE_DELAY_MS * 2 ** failures)
      failures += 1
      const jitter = base * (0.75 + Math.random() * 0.5)
      retryTimer = window.setTimeout(() => {
        retryTimer = undefined
        void connect()
      }, jitter)
    }

    const startPing = (activeWs: WebSocket, gen: number): void => {
      clearPingTimers()
      const sendPing = (): void => {
        if (gen !== generation || !running || activeWs.readyState !== WebSocket.OPEN) {
          return
        }
        pingSentPerf = performance.now()
        try {
          activeWs.send(JSON.stringify({ type: 'ping' }))
        } catch {
          abandon()
          scheduleReconnect()
          return
        }
        window.clearTimeout(pongTimeout)
        pongTimeout = window.setTimeout(() => {
          if (gen === generation && running) {
            abandon()
            scheduleReconnect()
          }
        }, PONG_TIMEOUT_MS)
      }
      // Measure server RTT right away so countdowns stay tightly calibrated.
      sendPing()
      pingTimer = window.setInterval(sendPing, PING_INTERVAL_MS)
    }

    const connect = async (): Promise<void> => {
      const gen = ++generation
      if (!navigator.onLine) {
        setState('offline')
        return
      }
      setState(hasOpenedBefore ? 'reconnecting' : 'connecting')

      let ticket
      try {
        ticket = await issueQuizProctorTicket(quizId)
      } catch (error: unknown) {
        if (gen !== generation || !running) {
          return
        }
        if (error instanceof ApiError && (error.status === 403 || error.status === 404)) {
          running = false
          setState('stopped')
          return
        }
        scheduleReconnect()
        return
      }

      if (gen !== generation || !running) {
        return
      }

      const url = toSocketUrl(API_BASE_URL, ticket.path)
      let socket: WebSocket
      try {
        socket = new WebSocket(url, [...ticket.subprotocols])
      } catch {
        scheduleReconnect()
        return
      }
      ws = socket

      socket.onopen = () => {
        if (gen !== generation || !running) {
          socket.close()
          return
        }
        failures = 0
        setState('open')
        startPing(socket, gen)
        if (hasOpenedBefore) {
          onReconnectRef.current()
        }
        hasOpenedBefore = true
      }

      socket.onmessage = (event: MessageEvent<unknown>) => {
        if (gen !== generation || !running || typeof event.data !== 'string') {
          return
        }
        const receivedPerf = performance.now()
        let parsedJson: unknown
        try {
          parsedJson = JSON.parse(event.data)
        } catch {
          return
        }
        const frame = parseProctorFrame(parsedJson)
        if (frame === null) {
          return
        }
        if (frame.type === 'pong') {
          window.clearTimeout(pongTimeout)
          pongTimeout = undefined
          if (frame.serverTimeMs !== null && pingSentPerf !== null) {
            clock.addRoundTrip(frame.serverTimeMs, pingSentPerf, receivedPerf)
          }
          pingSentPerf = null
          return
        }
        if (frame.serverTimeMs !== null) {
          clock.addOneWay(frame.serverTimeMs, receivedPerf)
        }
        onFrameRef.current(frame)
      }

      socket.onerror = () => {
        // Close event follows and triggers reconnect.
      }

      socket.onclose = () => {
        if (gen !== generation || !running) {
          return
        }
        clearPingTimers()
        ws = null
        scheduleReconnect()
      }
    }

    const handleOnline = (): void => {
      if (!running) {
        return
      }
      failures = 0
      abandon()
      void connect()
    }

    const handleOffline = (): void => {
      if (!running) {
        return
      }
      abandon()
      setState('offline')
    }

    window.addEventListener('online', handleOnline)
    window.addEventListener('offline', handleOffline)
    void connect()

    return () => {
      running = false
      window.removeEventListener('online', handleOnline)
      window.removeEventListener('offline', handleOffline)
      abandon()
    }
  }, [quizId, enabled, clock])

  return enabled && quizId !== '' ? state : 'stopped'
}
