import type { StatusTone } from '../../../components/ui/StatusIndicator.tsx'
import type { AuditTranslationKey } from '../../../core/i18n/locales/audit.id.ts'
import type { AuditLogEntry, AuditLogList } from './types.ts'

// Pure helpers of the audit log page, tested by the node test runner.

export const AUDIT_PAGE_SIZE = 50
export const MAX_AUDIT_SEARCH_LENGTH = 200

/** The filters as they are in the address; empty means no filter. */
export interface AuditFilters {
  readonly search: string
  readonly action: string
  readonly resourceType: string
  /** Days (`YYYY-MM-DD`) of the browser's time zone, both included. */
  readonly from: string
  readonly to: string
}

const DAY = /^([1-9]\d{3})-(\d{2})-(\d{2})$/

/** Local midnight at the start of a day, `offset` days later; null for no real day. */
function startOfDay(value: string, offset = 0): Date | null {
  const match = DAY.exec(value)
  if (match === null) {
    return null
  }
  const [year, month, day] = [Number(match[1]), Number(match[2]), Number(match[3])]
  const date = new Date(year, month - 1, day)
  if (date.getMonth() !== month - 1 || date.getDate() !== day) {
    return null
  }
  // By the calendar, since a day with a clock change does not have 24 hours.
  return new Date(year, month - 1, day + offset)
}

/** A day from the address, or '' when it is none. */
export function parseDay(raw: string | null): string {
  return raw !== null && startOfDay(raw) !== null ? raw : ''
}

export function auditFiltersFrom(params: URLSearchParams): AuditFilters {
  return {
    search: (params.get('q') ?? '').trim().slice(0, MAX_AUDIT_SEARCH_LENGTH),
    action: params.get('action') ?? '',
    resourceType: params.get('resource_type') ?? '',
    from: parseDay(params.get('from')),
    to: parseDay(params.get('to')),
  }
}

export function hasAuditFilters(filters: AuditFilters): boolean {
  return Object.values(filters).some((value) => value !== '')
}

export function isRangeReversed({ from, to }: Pick<AuditFilters, 'from' | 'to'>): boolean {
  return from !== '' && to !== '' && from > to
}

/**
 * The query of the list and the export. The days become instants here, because
 * only the browser knows the administrator's time zone.
 */
export function auditQuery(filters: AuditFilters): URLSearchParams {
  const query = new URLSearchParams()
  const add = (name: string, value: string | undefined): void => {
    if (value !== undefined && value !== '') {
      query.set(name, value)
    }
  }
  add('q', filters.search)
  add('action', filters.action)
  add('resource_type', filters.resourceType)
  add('from', startOfDay(filters.from)?.toISOString())
  add('to', startOfDay(filters.to, 1)?.toISOString())
  return query
}

/** The entries of the loaded pages, each once. */
export function mergeAuditPages(pages: readonly AuditLogList[]): readonly AuditLogEntry[] {
  const entries = new Map<string, AuditLogEntry>()
  for (const entry of pages.flatMap((page) => page.items)) {
    entries.set(entry.id, entry)
  }
  return [...entries.values()]
}

interface ActionMeta {
  readonly labelKey: AuditTranslationKey
  readonly tone: StatusTone
}

/** Danger takes something away, warning changes a result or access, success gives. */
const ACTIONS: Readonly<Record<string, ActionMeta>> = {
  'iam.role.assigned': { labelKey: 'admin.audit.action.roleAssigned', tone: 'success' },
  'iam.role.revoked': { labelKey: 'admin.audit.action.roleRevoked', tone: 'warning' },
  'iam.user.suspended': { labelKey: 'admin.audit.action.userSuspended', tone: 'danger' },
  'iam.user.activated': { labelKey: 'admin.audit.action.userActivated', tone: 'success' },
  'iam.user.deleted': { labelKey: 'admin.audit.action.userDeleted', tone: 'danger' },
  'iam.user.password_reset': { labelKey: 'admin.audit.action.passwordReset', tone: 'warning' },
  'iam.user.sign_in_updated': { labelKey: 'admin.audit.action.signInUpdated', tone: 'warning' },
  'gradebook.grade.overridden': { labelKey: 'admin.audit.action.gradeOverridden', tone: 'warning' },
  'gradebook.grade.override_removed': {
    labelKey: 'admin.audit.action.gradeOverrideRemoved',
    tone: 'warning',
  },
  'quiz.attempts.deleted': { labelKey: 'admin.audit.action.attemptsDeleted', tone: 'danger' },
  'quiz.attempt.force_submitted': {
    labelKey: 'admin.audit.action.attemptForceSubmitted',
    tone: 'danger',
  },
  'quiz.attempt.time_extended': {
    labelKey: 'admin.audit.action.attemptTimeExtended',
    tone: 'warning',
  },
  'site.smtp.updated': { labelKey: 'admin.audit.action.smtpUpdated', tone: 'neutral' },
  'site.auth_provider.updated': {
    labelKey: 'admin.audit.action.authProviderUpdated',
    tone: 'neutral',
  },
  'site.registration.updated': {
    labelKey: 'admin.audit.action.registrationUpdated',
    tone: 'neutral',
  },
  'site.settings.updated': { labelKey: 'admin.audit.action.settingsUpdated', tone: 'neutral' },
  'site.legal_page.updated': { labelKey: 'admin.audit.action.legalPageUpdated', tone: 'neutral' },
  'site.homepage.published': {
    labelKey: 'admin.audit.action.homepagePublished',
    tone: 'success',
  },
  'site.homepage.reset': { labelKey: 'admin.audit.action.homepageReset', tone: 'warning' },
  'certificate.issued': { labelKey: 'admin.audit.action.certificateIssued', tone: 'success' },
  'certificate.revoked': { labelKey: 'admin.audit.action.certificateRevoked', tone: 'danger' },
  'certificate.reinstated': {
    labelKey: 'admin.audit.action.certificateReinstated',
    tone: 'success',
  },
}

const RESOURCE_LABEL_KEYS: Readonly<Record<string, AuditTranslationKey>> = {
  user: 'admin.audit.resource.user',
  role_assignment: 'admin.audit.resource.roleAssignment',
  grade: 'admin.audit.resource.grade',
  quiz: 'admin.audit.resource.quiz',
  quiz_attempt: 'admin.audit.resource.quizAttempt',
  site_settings: 'admin.audit.resource.siteSettings',
  auth_provider: 'admin.audit.resource.authProvider',
  legal_page: 'admin.audit.resource.legalPage',
  homepage: 'admin.audit.resource.homepage',
  certificate: 'admin.audit.resource.certificate',
}

const CONTEXT_LABEL_KEYS: Readonly<Record<string, AuditTranslationKey>> = {
  system: 'admin.audit.context.system',
  category: 'admin.audit.context.category',
  course: 'admin.audit.context.course',
  activity: 'admin.audit.context.activity',
}

type Translate = (key: AuditTranslationKey) => string

/** Values also come from the address, so names such as `constructor` must not match. */
function lookUp<T>(table: Readonly<Record<string, T>>, value: string): T | undefined {
  return Object.hasOwn(table, value) ? table[value] : undefined
}

/** A value this version does not know, from a newer server, shows as it is. */
function labelOr(key: AuditTranslationKey | undefined, value: string, t: Translate): string {
  return key === undefined ? value : t(key)
}

export function auditActionLabel(action: string, t: Translate): string {
  return labelOr(lookUp(ACTIONS, action)?.labelKey, action, t)
}

export function auditActionTone(action: string): StatusTone {
  return lookUp(ACTIONS, action)?.tone ?? 'neutral'
}

export function auditResourceLabel(resourceType: string, t: Translate): string {
  return labelOr(lookUp(RESOURCE_LABEL_KEYS, resourceType), resourceType, t)
}

export function auditContextLabel(contextType: string, t: Translate): string {
  return labelOr(lookUp(CONTEXT_LABEL_KEYS, contextType), contextType, t)
}

/** Choices of a filter, sorted by label. A value from the address stays selectable. */
export function auditOptions(
  available: readonly string[],
  selected: string,
  label: (value: string) => string,
): readonly { readonly value: string; readonly label: string }[] {
  const values = new Set(selected === '' ? available : [...available, selected])
  return [...values]
    .map((value) => ({ value, label: label(value) }))
    .sort((a, b) => a.label.localeCompare(b.label))
}

const UUID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-([0-9a-f]{12})/gi

/**
 * Shortens the UUIDs of a resource ID for the table. The end is kept: UUIDv7
 * starts with the time, which rows of the same moment share.
 */
export function shortResourceId(id: string): string {
  return id.replace(UUID, (_, end: string) => `…${end.slice(-8)}`)
}

export function formatAuditDetails(details: AuditLogEntry['details']): string {
  return Object.keys(details).length === 0 ? '' : JSON.stringify(details, null, 2)
}
