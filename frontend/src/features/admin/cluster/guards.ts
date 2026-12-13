import type {
  ClusterCheckStatus,
  ClusterHACheck,
  ClusterHACheckKey,
  ClusterNode,
  ClusterNodeStatus,
  ClusterRuntime,
  ClusterStatusResponse,
  ClusterWebSocketCounts,
} from './types.ts'

const RUNTIMES: ReadonlySet<string> = new Set<ClusterRuntime>([
  'kubernetes',
  'container',
  'bare_metal',
])
const NODE_STATUSES: ReadonlySet<string> = new Set<ClusterNodeStatus>(['ready', 'draining'])
const CHECK_STATUSES: ReadonlySet<string> = new Set<ClusterCheckStatus>(['pass', 'warn', 'fail'])
const CHECK_KEYS: ReadonlySet<string> = new Set<ClusterHACheckKey>([
  'storage_driver',
  'trusted_proxies',
  'redis_pubsub',
  'background_worker',
  'config_source',
])

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

const isString = (value: unknown): value is string => typeof value === 'string'
const isFiniteNumber = (value: unknown): value is number =>
  typeof value === 'number' && Number.isFinite(value)
const optionalString = (value: unknown): boolean => value === undefined || isString(value)

export function isClusterWebSocketCounts(value: unknown): value is ClusterWebSocketCounts {
  return (
    isPlainRecord(value) &&
    isFiniteNumber(value['total']) &&
    isFiniteNumber(value['quiz']) &&
    isFiniteNumber(value['forum']) &&
    isFiniteNumber(value['proctor'])
  )
}

export function isClusterNode(value: unknown): value is ClusterNode {
  return (
    isPlainRecord(value) &&
    isString(value['node_id']) &&
    optionalString(value['pod_name']) &&
    optionalString(value['pod_namespace']) &&
    isString(value['version']) &&
    isString(value['started_at']) &&
    isFiniteNumber(value['uptime_seconds']) &&
    isString(value['status']) &&
    NODE_STATUSES.has(value['status']) &&
    isClusterWebSocketCounts(value['ws_connections']) &&
    isString(value['last_seen_at'])
  )
}

export function isClusterHACheck(value: unknown): value is ClusterHACheck {
  return (
    isPlainRecord(value) &&
    isString(value['key']) &&
    CHECK_KEYS.has(value['key']) &&
    isString(value['status']) &&
    CHECK_STATUSES.has(value['status']) &&
    isString(value['detail']) &&
    optionalString(value['value'])
  )
}

export function isClusterStatusResponse(value: unknown): value is ClusterStatusResponse {
  return (
    isPlainRecord(value) &&
    isString(value['serving_node_id']) &&
    isString(value['runtime']) &&
    RUNTIMES.has(value['runtime']) &&
    isString(value['checked_at']) &&
    Array.isArray(value['nodes']) &&
    value['nodes'].every(isClusterNode) &&
    Array.isArray(value['ha_checks']) &&
    value['ha_checks'].every(isClusterHACheck)
  )
}
