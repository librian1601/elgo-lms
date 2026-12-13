import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  formatClusterUptime,
  summarizeHAChecks,
  totalClusterWebSockets,
} from './clusterLogic.ts'
import { isClusterStatusResponse } from './guards.ts'
import type { ClusterStatusResponse } from './types.ts'

describe('cluster runtime guards and pure helpers', () => {
  it('validates ClusterStatusResponse strictly', () => {
    const sample: ClusterStatusResponse = {
      serving_node_id: 'elgo-pod-1',
      runtime: 'kubernetes',
      checked_at: '2026-12-13T11:30:00Z',
      nodes: [
        {
          node_id: 'elgo-pod-1',
          pod_name: 'elgo-pod-1',
          pod_namespace: 'elgo-lms',
          version: 'v1.6.0',
          started_at: '2026-12-13T09:00:00Z',
          uptime_seconds: 9000,
          status: 'ready',
          ws_connections: { total: 14, quiz: 10, forum: 3, proctor: 1 },
          last_seen_at: '2026-12-13T11:29:55Z',
        },
      ],
      ha_checks: [
        {
          key: 'storage_driver',
          status: 'pass',
          value: 's3',
          detail: 'Shared S3 storage active.',
        },
      ],
    }

    assert.equal(isClusterStatusResponse(sample), true)
    assert.equal(isClusterStatusResponse({ ...sample, runtime: 'unknown' }), false)
    assert.equal(isClusterStatusResponse(null), false)
  })

  it('formats uptime cleanly for id and en locales', () => {
    assert.equal(formatClusterUptime(42, 'en'), '42s')
    assert.equal(formatClusterUptime(42, 'id'), '42d')
    assert.equal(formatClusterUptime(125, 'en'), '2m 5s')
    assert.equal(formatClusterUptime(9000, 'en'), '2h 30m')
    assert.equal(formatClusterUptime(9000, 'id'), '2j 30m')
    assert.equal(formatClusterUptime(90_000, 'en'), '1d 1h')
    assert.equal(formatClusterUptime(-5, 'en'), '0s')
  })

  it('tallies HA check summaries and total cluster WebSockets', () => {
    const summary = summarizeHAChecks([
      { key: 'storage_driver', status: 'pass', detail: 'ok' },
      { key: 'trusted_proxies', status: 'warn', detail: 'warn' },
      { key: 'redis_pubsub', status: 'fail', detail: 'down' },
      { key: 'config_source', status: 'pass', detail: 'ok' },
    ])
    assert.deepEqual(summary, { pass: 2, warn: 1, fail: 1 })

    const ws = totalClusterWebSockets([
      {
        node_id: 'a',
        version: 'v1.6.0',
        started_at: '2026-12-13T10:00:00Z',
        uptime_seconds: 60,
        status: 'ready',
        ws_connections: { total: 10, quiz: 7, forum: 2, proctor: 1 },
        last_seen_at: '2026-12-13T10:01:00Z',
      },
      {
        node_id: 'b',
        version: 'v1.6.0',
        started_at: '2026-12-13T10:00:00Z',
        uptime_seconds: 60,
        status: 'draining',
        ws_connections: { total: 4, quiz: 3, forum: 1, proctor: 0 },
        last_seen_at: '2026-12-13T10:01:00Z',
      },
    ])
    assert.deepEqual(ws, { total: 14, quiz: 10, forum: 3, proctor: 1 })
  })
})
