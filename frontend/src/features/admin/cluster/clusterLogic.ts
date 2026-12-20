import type { SiteLocale } from '../../../api/types.ts'
import type { ClusterHACheck, ClusterNode, ClusterWebSocketCounts } from './types.ts'

export interface HACheckSummary {
  readonly pass: number
  readonly warn: number
  readonly fail: number
}

/** Formats node uptime in compact, localized human-readable units. */
export function formatClusterUptime(seconds: number, locale: SiteLocale): string {
  const safe = Math.max(0, Math.floor(seconds))
  const days = Math.floor(safe / 86_400)
  const hours = Math.floor((safe % 86_400) / 3_600)
  const minutes = Math.floor((safe % 3_600) / 60)
  const secs = safe % 60

  const units =
    locale === 'id'
      ? { d: 'h', h: 'j', m: 'm', s: 'd' }
      : { d: 'd', h: 'h', m: 'm', s: 's' }

  if (days > 0) {
    return hours > 0 ? `${days}${units.d} ${hours}${units.h}` : `${days}${units.d}`
  }
  if (hours > 0) {
    return minutes > 0 ? `${hours}${units.h} ${minutes}${units.m}` : `${hours}${units.h}`
  }
  if (minutes > 0) {
    return `${minutes}${units.m} ${secs}${units.s}`
  }
  return `${secs}${units.s}`
}

/** Tallies pass / warn / fail outcomes across HA readiness checks. */
export function summarizeHAChecks(checks: readonly ClusterHACheck[]): HACheckSummary {
  let pass = 0
  let warn = 0
  let fail = 0
  for (const check of checks) {
    if (check.status === 'pass') {
      pass += 1
    } else if (check.status === 'warn') {
      warn += 1
    } else {
      fail += 1
    }
  }
  return { pass, warn, fail }
}

/** Sums live WebSocket counts across all reported cluster nodes. */
export function totalClusterWebSockets(nodes: readonly ClusterNode[]): ClusterWebSocketCounts {
  let total = 0
  let quiz = 0
  let forum = 0
  let proctor = 0
  for (const node of nodes) {
    total += node.ws_connections.total
    quiz += node.ws_connections.quiz
    forum += node.ws_connections.forum
    proctor += node.ws_connections.proctor
  }
  return { total, quiz, forum, proctor }
}
