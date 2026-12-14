import type {
  DeploymentProfile,
  InstallArtifact,
  InstallDeploymentArtifacts,
} from './types.ts'

export const DEFAULT_K8S_NAMESPACE = 'elgo-lms'
export const DEFAULT_CLUSTER_DRAIN_SECONDS = 5
export const MAX_DRAIN_DELAY_SECONDS = 60
export const MAX_TRUSTED_PROXIES = 64

const DEPLOYMENT_PROFILES: ReadonlySet<string> = new Set<DeploymentProfile>([
  'standalone',
  'load_balancer',
  'kubernetes',
])

const DNS_1123_LABEL = /^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$/
const DECIMAL_UINT = /^\d+$/
const HEX_GROUP = /^[0-9a-fA-F]{1,4}$/

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function isDeploymentProfile(value: unknown): value is DeploymentProfile {
  return typeof value === 'string' && DEPLOYMENT_PROFILES.has(value)
}

export function isClusterProfile(profile: DeploymentProfile): boolean {
  return profile === 'load_balancer' || profile === 'kubernetes'
}

export function isValidDns1123Label(value: string): boolean {
  return DNS_1123_LABEL.test(value.trim())
}

/** Splits comma-, space-, or newline-separated proxy entries into trimmed tokens. */
export function parseTrustedProxiesInput(raw: string): string[] {
  return raw
    .split(/[\s,]+/)
    .map((item) => item.trim())
    .filter((item) => item.length > 0)
}

function isValidIPv4(raw: string): boolean {
  const parts = raw.split('.')
  if (parts.length !== 4) {
    return false
  }
  return parts.every((part) => {
    if (!DECIMAL_UINT.test(part) || (part.length > 1 && part.startsWith('0'))) {
      return false
    }
    const n = Number(part)
    return n >= 0 && n <= 255
  })
}

function isValidIPv6(raw: string): boolean {
  if (raw.includes('%') || raw.length === 0) {
    return false
  }
  const doubleColonParts = raw.split('::')
  if (doubleColonParts.length > 2) {
    return false
  }
  const left = doubleColonParts[0] === '' ? [] : (doubleColonParts[0]?.split(':') ?? [])
  const right =
    doubleColonParts.length === 2
      ? doubleColonParts[1] === ''
        ? []
        : (doubleColonParts[1]?.split(':') ?? [])
      : []

  // Handle IPv4-mapped IPv6 tail such as ::ffff:127.0.0.1
  let ipv4Tail = false
  const lastRight = right.at(-1)
  if (lastRight !== undefined && lastRight.includes('.')) {
    if (!isValidIPv4(lastRight)) {
      return false
    }
    ipv4Tail = true
  } else if (doubleColonParts.length === 1) {
    const lastLeft = left.at(-1)
    if (lastLeft !== undefined && lastLeft.includes('.')) {
      if (!isValidIPv4(lastLeft)) {
        return false
      }
      ipv4Tail = true
    }
  }

  const checkGroups = (groups: readonly string[], skipLast: boolean): boolean => {
    const end = skipLast ? groups.length - 1 : groups.length
    for (let i = 0; i < end; i += 1) {
      const group = groups[i]
      if (group === undefined || !HEX_GROUP.test(group)) {
        return false
      }
    }
    return true
  }

  if (doubleColonParts.length === 2) {
    if (!checkGroups(left, false) || !checkGroups(right, ipv4Tail)) {
      return false
    }
    const count = left.length + right.length + (ipv4Tail ? 1 : 0)
    return count < 8
  }
  if (!checkGroups(left, ipv4Tail)) {
    return false
  }
  return left.length + (ipv4Tail ? 1 : 0) === 8
}

/** Validates a single IPv4, IPv6, IPv4 CIDR (/0..32), or IPv6 CIDR (/0..128) entry. */
export function isValidTrustedProxyToken(token: string): boolean {
  const trimmed = token.trim()
  if (trimmed.length === 0) {
    return false
  }
  const slashIdx = trimmed.indexOf('/')
  if (slashIdx === -1) {
    return isValidIPv4(trimmed) || isValidIPv6(trimmed)
  }
  if (trimmed.indexOf('/', slashIdx + 1) !== -1) {
    return false
  }
  const addr = trimmed.slice(0, slashIdx)
  const prefixText = trimmed.slice(slashIdx + 1)
  if (!DECIMAL_UINT.test(prefixText)) {
    return false
  }
  const prefix = Number(prefixText)
  if (isValidIPv4(addr)) {
    return prefix >= 0 && prefix <= 32
  }
  if (isValidIPv6(addr)) {
    return prefix >= 0 && prefix <= 128
  }
  return false
}

export function isInstallArtifact(value: unknown): value is InstallArtifact {
  return (
    isPlainRecord(value) &&
    typeof value['filename'] === 'string' &&
    typeof value['media_type'] === 'string' &&
    typeof value['contains_secrets'] === 'boolean' &&
    typeof value['content'] === 'string'
  )
}

export function isInstallDeploymentArtifacts(value: unknown): value is InstallDeploymentArtifacts {
  return (
    isPlainRecord(value) &&
    isDeploymentProfile(value['profile']) &&
    typeof value['config_written'] === 'boolean' &&
    Array.isArray(value['files']) &&
    value['files'].every(isInstallArtifact)
  )
}
