import { ApiError } from '../../../api/types.ts'

const READABLE_DATE_FORMATTER = new Intl.DateTimeFormat('en-US', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})

const READABLE_TIME_FORMATTER = new Intl.DateTimeFormat('en-US', {
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false,
})

export function formatReadableDate(timestamp: string): string {
  const parsed = new Date(timestamp)
  if (Number.isNaN(parsed.getTime())) {
    return timestamp
  }
  return READABLE_DATE_FORMATTER.format(parsed)
}

export function formatReadableTime(timestamp: string): string {
  const parsed = new Date(timestamp)
  if (Number.isNaN(parsed.getTime())) {
    return timestamp
  }
  return READABLE_TIME_FORMATTER.format(parsed)
}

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

const DOMAIN_LABELS: Readonly<Record<string, string>> = {
  user: 'Users',
  role: 'Roles',
  course: 'Courses',
  category: 'Categories',
  enrolment: 'Enrolments',
  enrollment: 'Enrolments',
  quiz: 'Quizzes',
  assignment: 'Assignments',
  grade: 'Gradebook',
  gradebook: 'Gradebook',
  system: 'System',
  general: 'General',
}

const CONTEXT_TYPE_LABELS: Readonly<Record<string, string>> = {
  system: 'System-wide',
  category: 'Category',
  course: 'Course',
  activity: 'Activity',
}

function capitalizeWord(word: string): string {
  if (word.length === 0) {
    return word
  }
  return word.charAt(0).toUpperCase() + word.slice(1)
}

export function formatDomainLabel(domain: string): string {
  const mapped = DOMAIN_LABELS[domain.toLowerCase()]
  if (mapped !== undefined) {
    return mapped
  }
  return capitalizeWord(domain.replace(/[_-]+/g, ' '))
}

export function formatContextTypeLabel(contextType: string): string {
  return CONTEXT_TYPE_LABELS[contextType.toLowerCase()] ?? capitalizeWord(contextType)
}

export function formatCapabilityLabel(capability: string): string {
  const colonIndex = capability.indexOf(':')
  if (colonIndex <= 0) {
    return capitalizeWord(capability.replace(/[_-]+/g, ' '))
  }
  const domain = capability.slice(0, colonIndex).replace(/[_-]+/g, ' ')
  const action = capability.slice(colonIndex + 1).replace(/[_-]+/g, ' ')
  return `${capitalizeWord(action)} ${domain}`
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
