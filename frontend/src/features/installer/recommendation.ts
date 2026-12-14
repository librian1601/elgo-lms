import { parseTrustedProxiesInput } from './deploymentProfile.ts'
import type {
  ClusterRuntime,
  DeploymentProfile,
  InstallHostProfile,
  InstallSslMode,
} from './types.ts'

export const DEFAULT_CONCURRENT_EXAM_USERS = 150
export const MAX_CONCURRENT_EXAM_USERS = 100000
export const LARGE_SCALE_EXAM_THRESHOLD = 3000

const MIB = 1024 * 1024
const GIB = 1024 * MIB
export const LOW_DISK_THRESHOLD_BYTES = 2 * GIB

export const CONCURRENT_USER_PRESETS = [200, 500, 1500, 4000] as const

export const TRUSTED_PROXY_LOCAL_PRESET = ['127.0.0.1/32'] as const
export const TRUSTED_PROXY_PRIVATE_PRESET = [
  '10.0.0.0/8',
  '172.16.0.0/12',
  '192.168.0.0/16',
] as const

export const LOCAL_LAN_TRUSTED_PROXIES_PRESET = '127.0.0.1/32, 192.168.0.0/16'
export const CLOUD_HOSTING_TRUSTED_PROXIES_PRESET = '127.0.0.1/32, 10.0.0.0/8, 172.16.0.0/12'

export type HostingEnvironment = 'local_lan' | 'cloud_hosting'
export type ServerTier = 'standard_pc' | 'vps_dedicated' | 'k8s_cluster'

export type ServerFit = 'comfortable' | 'tight' | 'undersized'

export type RecommendationReasonCode =
  | 'kubernetes_runtime'
  | 'k8s_cluster_selected'
  | 'large_scale_kubernetes'
  | 'standard_pc_ha_load_balancer'
  | 'standard_pc_scale_load_balancer'
  | 'ha_required'
  | 'exceeds_single_node'
  | 'standalone_sufficient'

export type RecommendationTipCode =
  | 'low_disk_local_storage'
  | 'undersized_host_for_target'
  | 'tight_headroom_host'
  | 'standard_pc_no_kubernetes'
  | 'lb_alternative_for_large_scale'
  | 'prepare_s3_and_proxy'
  | 'standalone_simple_ops'

export type EnvironmentGuidanceHintKey =
  | 'local_lan_standalone'
  | 'local_lan_load_balancer'
  | 'local_lan_kubernetes'
  | 'cloud_hosting_standalone'
  | 'cloud_hosting_load_balancer'
  | 'cloud_hosting_kubernetes'

export interface SuggestedFormDefaults {
  readonly sslMode: InstallSslMode
  readonly s3ForcePathStyle: boolean
  readonly trustedProxiesPreset: string
  readonly guidanceHintKey: EnvironmentGuidanceHintKey
}

export interface RecommendationInput {
  readonly hostProfile: InstallHostProfile | null
  readonly concurrentExamUsers: number
  readonly requireHighAvailability: boolean
  readonly hostingEnvironment: HostingEnvironment
  readonly serverTier: ServerTier
}

export interface ProfileRecommendation {
  readonly recommendedProfile: DeploymentProfile
  readonly estimatedSingleNodeCapacity: number
  readonly recommendedNodes: number
  readonly serverFit: ServerFit
  readonly reasonCode: RecommendationReasonCode
  readonly tips: readonly RecommendationTipCode[]
  readonly suggestedFormDefaults: SuggestedFormDefaults
}

const CLUSTER_RUNTIMES: ReadonlySet<string> = new Set<ClusterRuntime>([
  'kubernetes',
  'container',
  'bare_metal',
])

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function isClusterRuntime(value: unknown): value is ClusterRuntime {
  return typeof value === 'string' && CLUSTER_RUNTIMES.has(value)
}

export function isInstallHostProfile(value: unknown): value is InstallHostProfile {
  return (
    isPlainRecord(value) &&
    typeof value['cpu_cores'] === 'number' &&
    Number.isInteger(value['cpu_cores']) &&
    value['cpu_cores'] >= 1 &&
    typeof value['memory_bytes'] === 'number' &&
    Number.isFinite(value['memory_bytes']) &&
    value['memory_bytes'] >= 0 &&
    typeof value['disk_free_bytes'] === 'number' &&
    Number.isFinite(value['disk_free_bytes']) &&
    value['disk_free_bytes'] >= 0 &&
    isClusterRuntime(value['runtime']) &&
    typeof value['os'] === 'string' &&
    typeof value['arch'] === 'string'
  )
}

/**
 * Infers the initial hosting environment from the detected runtime and current
 * PostgreSQL host field (bare_metal + 127.0.0.1 defaults to local_lan).
 */
export function inferDefaultHostingEnvironment(
  hostProfile: InstallHostProfile | null,
  databaseHost: string,
): HostingEnvironment {
  const normalizedHost = databaseHost.trim().toLowerCase()
  const isLocalDbHost = normalizedHost === '127.0.0.1' || normalizedHost === 'localhost'
  const isBareMetalOrUnknown = hostProfile === null || hostProfile.runtime === 'bare_metal'
  return isBareMetalOrUnknown && isLocalDbHost ? 'local_lan' : 'cloud_hosting'
}

/**
 * Infers the initial server tier from the detected runtime (Kubernetes pods
 * default to k8s_cluster; all other hosts default to vps_dedicated).
 */
export function inferDefaultServerTier(hostProfile: InstallHostProfile | null): ServerTier {
  if (hostProfile?.runtime === 'kubernetes') {
    return 'k8s_cluster'
  }
  return 'vps_dedicated'
}

/**
 * Estimates conservative concurrent exam-taker capacity for a single node
 * running elgo-lms based on available vCPU cores and RAM.
 */
export function estimateSingleNodeCapacity(hostProfile: InstallHostProfile | null): number {
  if (hostProfile === null) {
    return 400
  }
  const cores = hostProfile.cpu_cores
  const hasMem = hostProfile.memory_bytes > 0
  const ramGiB = hasMem ? hostProfile.memory_bytes / GIB : 0

  // Small host (< 2 vCPU or < ~2 GiB RAM accounting for kernel reserve).
  if (cores < 2 || (hasMem && ramGiB < 1.8)) {
    return 150
  }
  // Large host (>= 8 vCPU and >= ~16 GiB RAM).
  if (cores >= 8 && (!hasMem || ramGiB >= 14)) {
    return 2500
  }
  // Medium host (>= 4 vCPU and >= ~4 GiB RAM).
  if (cores >= 4 && (!hasMem || ramGiB >= 3.5)) {
    return 1200
  }
  // Standard VPS (2–3 vCPU, 2–4 GiB RAM, or CPU-rich host constrained by RAM).
  return 400
}

function normalizeConcurrentUsers(raw: number): number {
  if (!Number.isFinite(raw) || raw < 1) {
    return 1
  }
  return Math.min(Math.round(raw), MAX_CONCURRENT_EXAM_USERS)
}

function resolveGuidanceHintKey(
  hostingEnvironment: HostingEnvironment,
  profile: DeploymentProfile,
): EnvironmentGuidanceHintKey {
  if (hostingEnvironment === 'local_lan') {
    if (profile === 'kubernetes') {
      return 'local_lan_kubernetes'
    }
    if (profile === 'load_balancer') {
      return 'local_lan_load_balancer'
    }
    return 'local_lan_standalone'
  }
  if (profile === 'kubernetes') {
    return 'cloud_hosting_kubernetes'
  }
  if (profile === 'load_balancer') {
    return 'cloud_hosting_load_balancer'
  }
  return 'cloud_hosting_standalone'
}

function buildSuggestedFormDefaults(
  hostingEnvironment: HostingEnvironment,
  profile: DeploymentProfile,
): SuggestedFormDefaults {
  const isLocalLan = hostingEnvironment === 'local_lan'
  return {
    sslMode: isLocalLan ? 'prefer' : 'require',
    s3ForcePathStyle: isLocalLan,
    trustedProxiesPreset: isLocalLan
      ? LOCAL_LAN_TRUSTED_PROXIES_PRESET
      : CLOUD_HOSTING_TRUSTED_PROXIES_PRESET,
    guidanceHintKey: resolveGuidanceHintKey(hostingEnvironment, profile),
  }
}

/**
 * Deterministically recommends a deployment profile, estimated replica count,
 * host fit indicator, primary reason, tips, and safe starting form defaults.
 */
export function recommendDeploymentProfile(input: RecommendationInput): ProfileRecommendation {
  const users = normalizeConcurrentUsers(input.concurrentExamUsers)
  const capacity = estimateSingleNodeCapacity(input.hostProfile)

  let recommendedProfile: DeploymentProfile
  let reasonCode: RecommendationReasonCode

  if (input.serverTier === 'k8s_cluster' || input.hostProfile?.runtime === 'kubernetes') {
    recommendedProfile = 'kubernetes'
    reasonCode =
      input.hostProfile?.runtime === 'kubernetes' ? 'kubernetes_runtime' : 'k8s_cluster_selected'
  } else if (input.serverTier === 'standard_pc') {
    // Standard lab PCs should never be pushed onto Kubernetes even for >3,000
    // concurrent users; recommend Load Balancer with 2+ PCs + central services.
    if (input.requireHighAvailability) {
      recommendedProfile = 'load_balancer'
      reasonCode = 'standard_pc_ha_load_balancer'
    } else if (users > capacity) {
      recommendedProfile = 'load_balancer'
      reasonCode = 'standard_pc_scale_load_balancer'
    } else {
      recommendedProfile = 'standalone'
      reasonCode = 'standalone_sufficient'
    }
  } else if (users > LARGE_SCALE_EXAM_THRESHOLD) {
    recommendedProfile = 'kubernetes'
    reasonCode = 'large_scale_kubernetes'
  } else if (input.requireHighAvailability) {
    recommendedProfile = 'load_balancer'
    reasonCode = 'ha_required'
  } else if (users > capacity) {
    recommendedProfile = 'load_balancer'
    reasonCode = 'exceeds_single_node'
  } else {
    recommendedProfile = 'standalone'
    reasonCode = 'standalone_sufficient'
  }

  const recommendedNodes =
    recommendedProfile === 'standalone'
      ? 1
      : Math.max(2, Math.ceil(users / Math.max(400, capacity)))

  const lowDisk =
    input.hostProfile !== null &&
    input.hostProfile.disk_free_bytes > 0 &&
    input.hostProfile.disk_free_bytes < LOW_DISK_THRESHOLD_BYTES

  const tightThreshold = Math.floor(capacity * 0.75)
  let serverFit: ServerFit = 'comfortable'
  if (users > capacity) {
    serverFit = 'undersized'
  } else if (users > tightThreshold || (recommendedProfile === 'standalone' && lowDisk)) {
    serverFit = 'tight'
  }

  const tips: RecommendationTipCode[] = []
  if (lowDisk) {
    tips.push('low_disk_local_storage')
  }
  if (serverFit === 'undersized') {
    tips.push('undersized_host_for_target')
  } else if (serverFit === 'tight' && users > tightThreshold) {
    tips.push('tight_headroom_host')
  }
  if (input.serverTier === 'standard_pc' && recommendedProfile === 'load_balancer') {
    tips.push('standard_pc_no_kubernetes')
  }
  if (reasonCode === 'large_scale_kubernetes') {
    tips.push('lb_alternative_for_large_scale')
  }
  if (recommendedProfile === 'standalone') {
    tips.push('standalone_simple_ops')
  } else {
    tips.push('prepare_s3_and_proxy')
  }

  return {
    recommendedProfile,
    estimatedSingleNodeCapacity: capacity,
    recommendedNodes,
    serverFit,
    reasonCode,
    tips,
    suggestedFormDefaults: buildSuggestedFormDefaults(input.hostingEnvironment, recommendedProfile),
  }
}

/** Formats byte counts into compact human-readable GB/MB strings for host specs. */
export function formatBytesCompact(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return '0 MB'
  }
  if (bytes >= GIB) {
    const gib = bytes / GIB
    const rounded = gib >= 10 ? Math.round(gib) : Math.round(gib * 10) / 10
    return `${rounded} GB`
  }
  const mib = Math.max(1, Math.round(bytes / MIB))
  return `${mib} MB`
}

/**
 * Appends preset CIDR tokens to an existing Trusted Proxies textarea value
 * without introducing duplicates.
 */
export function mergeTrustedProxyPreset(
  currentRaw: string,
  additions: readonly string[],
): string {
  const existing = parseTrustedProxiesInput(currentRaw)
  const seen = new Set(existing.map((entry) => entry.toLowerCase()))
  const merged = [...existing]
  for (const candidate of additions) {
    const trimmed = candidate.trim()
    if (trimmed.length === 0) {
      continue
    }
    const key = trimmed.toLowerCase()
    if (!seen.has(key)) {
      seen.add(key)
      merged.push(trimmed)
    }
  }
  return merged.join(', ')
}
