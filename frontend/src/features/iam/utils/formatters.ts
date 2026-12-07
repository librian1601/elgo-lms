import { ApiError } from '../../../api/types.ts'

export function formatUtcTimestamp(timestamp: string): string {
  const parsed = new Date(timestamp)
  if (Number.isNaN(parsed.getTime())) {
    return timestamp
  }
  return parsed.toISOString().replace('T', ' ').replace(/\.\d{3}Z$/, ' UTC')
}

export function formatUtcDate(timestamp: string): string {
  const parsed = new Date(timestamp)
  if (Number.isNaN(parsed.getTime())) {
    return timestamp
  }
  return parsed.toISOString().slice(0, 10)
}

export interface ParsedFormError {
  readonly message: string
  readonly details: Readonly<Record<string, string>>
}

const EMPTY_DETAILS: Readonly<Record<string, string>> = Object.freeze({})

export function extractProblemError(error: unknown, fallbackMessage: string): ParsedFormError {
  if (error instanceof ApiError) {
    return {
      message: error.message,
      details: error.details ?? EMPTY_DETAILS,
    }
  }
  if (error instanceof Error && error.message.trim().length > 0) {
    return {
      message: error.message,
      details: EMPTY_DETAILS,
    }
  }
  return {
    message: fallbackMessage,
    details: EMPTY_DETAILS,
  }
}

export interface CapabilityGroup {
  readonly domain: string
  readonly capabilities: readonly string[]
}

export function groupCapabilitiesByDomain(
  capabilities: readonly string[],
): readonly CapabilityGroup[] {
  const map = new Map<string, string[]>()
  for (const key of capabilities) {
    const colonIndex = key.indexOf(':')
    const domain = colonIndex > 0 ? key.slice(0, colonIndex) : 'general'
    const existing = map.get(domain)
    if (existing !== undefined) {
      existing.push(key)
    } else {
      map.set(domain, [key])
    }
  }

  return Array.from(map.entries())
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([domain, items]) => ({
      domain,
      capabilities: [...items].sort((a, b) => a.localeCompare(b)),
    }))
}
