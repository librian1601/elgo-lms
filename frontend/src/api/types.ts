import type { components, operations, paths } from './generated/schema.d.ts'

export type ApiPath = keyof paths
export type HealthResponse = components['schemas']['HealthResponse']
export type HealthStatus = components['schemas']['HealthStatus']
export type DependencyStatus = components['schemas']['DependencyStatus']
export type GetHealthResponse =
  | operations['getHealth']['responses'][200]['content']['application/json']
  | operations['getHealth']['responses'][503]['content']['application/json']

export type ProblemDetail = components['schemas']['ProblemDetail']
export type ContextType = components['schemas']['ContextType']
export type LoginRequest = components['schemas']['LoginRequest']
export type LdapLoginRequest = components['schemas']['LdapLoginRequest']
export type SessionResponse = components['schemas']['SessionResponse']
export type User = components['schemas']['User']
export type AuthMethod = components['schemas']['AuthMethod']
export type ApprovalStatus = components['schemas']['ApprovalStatus']
export type EmailVisibility = components['schemas']['EmailVisibility']
export type UserProfile = components['schemas']['UserProfile']
export type UserDetail = components['schemas']['UserDetail']
export type MeResponse = components['schemas']['MeResponse']
export type UserList = components['schemas']['UserList']
export type UserApprovalResponse = components['schemas']['UserApprovalResponse']
export type CreateUserRequest = components['schemas']['CreateUserRequest']
export type CreateUserResponse = components['schemas']['CreateUserResponse']
export type UpdateUserRequest = components['schemas']['UpdateUserRequest']
export type UpdateAccountProfileRequest = components['schemas']['UpdateAccountProfileRequest']
export type ChangePasswordRequest = components['schemas']['ChangePasswordRequest']
export type AvatarUploadResponse = components['schemas']['AvatarUploadResponse']
export type InterestList = components['schemas']['InterestList']
export type UserImportPreviewStatus = components['schemas']['UserImportPreviewStatus']
export type UserImportPreviewRow = components['schemas']['UserImportPreviewRow']
export type UserImportPreviewResponse = components['schemas']['UserImportPreviewResponse']
export type UserImportRowStatus = components['schemas']['UserImportRowStatus']
export type UserImportResultRow = components['schemas']['UserImportResultRow']
export type UserImportExecuteResponse = components['schemas']['UserImportExecuteResponse']
export type Role = components['schemas']['Role']
export type RoleList = components['schemas']['RoleList']
export type RoleAssignment = components['schemas']['RoleAssignment']
export type AssignRoleRequest = components['schemas']['AssignRoleRequest']
export type SiteLocale = components['schemas']['SiteLocale']
export type BuiltinLocale = 'id' | 'en'
export type TextDirection = components['schemas']['TextDirection']
export type SupportedLocale = components['schemas']['SupportedLocale']
export type AcademicTermSettings = components['schemas']['AcademicTermSettings']
export type SiteSettings = components['schemas']['SiteSettings']
export type UpdateSiteSettingsRequest = components['schemas']['UpdateSiteSettingsRequest']
export type PatchAdminSiteSettingsRequest = components['schemas']['PatchAdminSiteSettingsRequest']
export type CalendarEventSourceType = components['schemas']['CalendarEventSourceType']
export type CalendarEvent = components['schemas']['CalendarEvent']
export type CalendarCourseOption = components['schemas']['CalendarCourseOption']
export type CalendarEventList = components['schemas']['CalendarEventList']
export type CalendarFeedTokenStatus = components['schemas']['CalendarFeedTokenStatus']
export type CalendarFeedTokenIssued = components['schemas']['CalendarFeedTokenIssued']
export type NotificationCategory = components['schemas']['NotificationCategory']
export type NotificationItem = components['schemas']['Notification']
export type NotificationList = components['schemas']['NotificationList']
export type NotificationUnreadCount = components['schemas']['NotificationUnreadCount']
export type MarkAllNotificationsReadResponse = components['schemas']['MarkAllNotificationsReadResponse']
export type NotificationPreference = components['schemas']['NotificationPreference']
export type NotificationPreferencesResponse = components['schemas']['NotificationPreferencesResponse']
export type UpdateNotificationPreferencesRequest = components['schemas']['UpdateNotificationPreferencesRequest']
export type RealtimeTicket = components['schemas']['RealtimeTicket']
export type LanguageBundle = components['schemas']['LanguageBundle']
export type LanguagePackSummary = components['schemas']['LanguagePackSummary']
export type LanguagePackList = components['schemas']['LanguagePackList']
export type LanguageImportMode = components['schemas']['LanguageImportMode']
export type UpsertLanguagePackRequest = components['schemas']['UpsertLanguagePackRequest']
export type PatchLanguagePackRequest = components['schemas']['PatchLanguagePackRequest']

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details?: Readonly<Record<string, string>>

  constructor(
    status: number,
    code: string,
    message: string,
    details?: Readonly<Record<string, string>>,
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    if (details !== undefined) {
      this.details = details
    }
  }
}

const DEFAULT_API_BASE_URL = 'http://localhost:8080'

function resolveApiBaseUrl(): string {
  // Vite defines `env`; the unit tests run in plain Node, where it is missing.
  const configured = import.meta.env?.VITE_API_BASE_URL?.trim()
  const baseUrl = configured && configured.length > 0 ? configured : DEFAULT_API_BASE_URL
  return baseUrl.replace(/\/+$/, '')
}

export const API_BASE_URL: string = resolveApiBaseUrl()

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function parseProblemDetail(payload: unknown): ProblemDetail | null {
  if (!isRecord(payload)) {
    return null
  }
  const code = payload['code']
  const message = payload['message']
  if (typeof code !== 'string' || typeof message !== 'string') {
    return null
  }

  const rawDetails = payload['details']
  let details: Record<string, string> | undefined
  if (isRecord(rawDetails)) {
    const parsed: Record<string, string> = {}
    for (const [key, value] of Object.entries(rawDetails)) {
      if (typeof value === 'string') {
        parsed[key] = value
      }
    }
    if (Object.keys(parsed).length > 0) {
      details = parsed
    }
  }

  return {
    code,
    message,
    ...(details !== undefined ? { details } : {}),
  }
}

export function isHealthStatus(value: unknown): value is HealthStatus {
  return value === 'ok' || value === 'degraded' || value === 'setup_required'
}

export function isDependencyStatus(value: unknown): value is DependencyStatus {
  return value === 'up' || value === 'down' || value === 'unconfigured'
}

export function isHealthResponse(value: unknown): value is GetHealthResponse {
  if (!isRecord(value)) {
    return false
  }
  return (
    isHealthStatus(value['status']) &&
    isDependencyStatus(value['database']) &&
    isDependencyStatus(value['redis']) &&
    typeof value['timestamp'] === 'string'
  )
}

export function isContextType(value: unknown): value is ContextType {
  return value === 'system' || value === 'category' || value === 'course' || value === 'activity'
}

export function isAuthMethod(value: unknown): value is AuthMethod {
  return (
    value === 'manual' ||
    value === 'email' ||
    value === 'oauth2' ||
    value === 'oidc' ||
    value === 'ldap' ||
    value === 'cas' ||
    value === 'nologin'
  )
}

export function isApprovalStatus(value: unknown): value is ApprovalStatus {
  return value === 'approved' || value === 'pending' || value === 'rejected'
}

export function isEmailVisibility(value: unknown): value is EmailVisibility {
  return value === 'course_participants' || value === 'hidden' || value === 'everyone'
}

function isOptionalString(value: unknown): value is string | undefined {
  return value === undefined || typeof value === 'string'
}

function isStringArray(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item): item is string => typeof item === 'string')
}

export function isUser(value: unknown): value is User {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['id'] === 'string' &&
    typeof value['email'] === 'string' &&
    typeof value['username'] === 'string' &&
    typeof value['first_name'] === 'string' &&
    typeof value['last_name'] === 'string' &&
    typeof value['full_name'] === 'string' &&
    isAuthMethod(value['auth_method']) &&
    typeof value['suspended'] === 'boolean' &&
    typeof value['is_active'] === 'boolean' &&
    typeof value['force_password_change'] === 'boolean' &&
    isEmailVisibility(value['email_visibility']) &&
    typeof value['email_verified'] === 'boolean' &&
    isApprovalStatus(value['approval_status']) &&
    isOptionalString(value['rejection_reason']) &&
    isOptionalString(value['avatar_url']) &&
    isOptionalString(value['avatar_description']) &&
    typeof value['created_at'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}

const PROFILE_TEXT_FIELDS = [
  'city',
  'country',
  'timezone',
  'description',
  'first_name_phonetic',
  'last_name_phonetic',
  'middle_name',
  'alternate_name',
  'id_number',
  'institution',
  'department',
  'phone',
  'mobile_phone',
  'address',
] as const satisfies readonly (keyof UserProfile)[]

export function isUserProfile(value: unknown): value is UserProfile {
  if (!isRecord(value)) {
    return false
  }
  return (
    PROFILE_TEXT_FIELDS.every((field) => typeof value[field] === 'string') &&
    isSiteLocale(value['preferred_language']) &&
    isStringArray(value['interests'])
  )
}

export function isRole(value: unknown): value is Role {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['id'] === 'string' &&
    typeof value['slug'] === 'string' &&
    typeof value['name'] === 'string' &&
    typeof value['description'] === 'string' &&
    typeof value['is_system'] === 'boolean'
  )
}

export function isRoleList(value: unknown): value is RoleList {
  if (!isRecord(value)) {
    return false
  }
  return Array.isArray(value['items']) && value['items'].every(isRole)
}

export function isRoleAssignment(value: unknown): value is RoleAssignment {
  if (!isRecord(value)) {
    return false
  }
  const contextId = value['context_id']
  return (
    typeof value['id'] === 'string' &&
    typeof value['role_id'] === 'string' &&
    typeof value['role_slug'] === 'string' &&
    typeof value['role_name'] === 'string' &&
    isContextType(value['context_type']) &&
    (contextId === undefined || typeof contextId === 'string') &&
    typeof value['created_at'] === 'string'
  )
}

function hasRoles(value: User): boolean {
  const roles = (value as Record<string, unknown>)['roles']
  return Array.isArray(roles) && roles.every(isRoleAssignment)
}

export function isUserDetail(value: unknown): value is UserDetail {
  return isUser(value) && hasRoles(value) && isUserProfile((value as Record<string, unknown>)['profile'])
}

export function isCreateUserResponse(value: unknown): value is CreateUserResponse {
  if (!isUserDetail(value)) {
    return false
  }
  const record = value as Record<string, unknown>
  return (
    isOptionalString(record['generated_password']) && typeof record['email_notified'] === 'boolean'
  )
}

export function isMeResponse(value: unknown): value is MeResponse {
  if (!isUser(value)) {
    return false
  }
  const record = value as Record<string, unknown>
  const preferredLanguage = record['preferred_language']
  return (
    hasRoles(value) &&
    isStringArray(record['capabilities']) &&
    (preferredLanguage === undefined || isSiteLocale(preferredLanguage))
  )
}

export function isAvatarUploadResponse(value: unknown): value is AvatarUploadResponse {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['avatar_url'] === 'string' &&
    typeof value['content_type'] === 'string' &&
    typeof value['file_size'] === 'number'
  )
}

export function isInterestList(value: unknown): value is InterestList {
  return isRecord(value) && isStringArray(value['items'])
}

export function isSessionResponse(value: unknown): value is SessionResponse {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['access_token'] === 'string' &&
    typeof value['expires_in'] === 'number' &&
    isUser(value['user'])
  )
}

export function isUserList(value: unknown): value is UserList {
  if (!isRecord(value)) {
    return false
  }
  return (
    Array.isArray(value['items']) &&
    value['items'].every(isUser) &&
    typeof value['pending_approval_count'] === 'number' &&
    typeof value['total'] === 'number' &&
    typeof value['limit'] === 'number' &&
    typeof value['offset'] === 'number'
  )
}

export function isUserApprovalResponse(value: unknown): value is UserApprovalResponse {
  return isRecord(value) && isUser(value['user']) && typeof value['email_notified'] === 'boolean'
}

const LOCALE_CODE_REGEX = /^[a-z]{2,3}(-[a-z0-9]{2,4})?$/

export function isSiteLocale(value: unknown): value is SiteLocale {
  return typeof value === 'string' && LOCALE_CODE_REGEX.test(value)
}

export function isBuiltinLocale(value: unknown): value is BuiltinLocale {
  return value === 'id' || value === 'en'
}

export function isTextDirection(value: unknown): value is TextDirection {
  return value === 'ltr' || value === 'rtl'
}

export function isSupportedLocale(value: unknown): value is SupportedLocale {
  if (!isRecord(value)) {
    return false
  }
  return (
    isSiteLocale(value['code']) &&
    typeof value['name'] === 'string' &&
    typeof value['native_name'] === 'string' &&
    typeof value['bcp47'] === 'string' &&
    isTextDirection(value['dir']) &&
    typeof value['is_builtin'] === 'boolean' &&
    typeof value['version'] === 'number'
  )
}

export function isAcademicTermSettings(value: unknown): value is AcademicTermSettings {
  if (!isRecord(value)) {
    return false
  }
  const startDate = value['start_date']
  const endDate = value['end_date']
  return (
    typeof value['name'] === 'string' &&
    (startDate === undefined || startDate === null || typeof startDate === 'string') &&
    (endDate === undefined || endDate === null || typeof endDate === 'string') &&
    typeof value['is_active'] === 'boolean' &&
    typeof value['is_visible'] === 'boolean'
  )
}

export function isSiteSettings(value: unknown): value is SiteSettings {
  if (!isRecord(value)) {
    return false
  }
  const updatedAt = value['updated_at']
  return (
    isSiteLocale(value['default_locale']) &&
    Array.isArray(value['supported_locales']) &&
    value['supported_locales'].length > 0 &&
    value['supported_locales'].every(isSupportedLocale) &&
    isAcademicTermSettings(value['academic_term']) &&
    (updatedAt === undefined || typeof updatedAt === 'string')
  )
}

function isStringRecord(value: unknown): value is Record<string, string> {
  if (!isRecord(value)) {
    return false
  }
  return Object.values(value).every((entry) => typeof entry === 'string')
}

export function isLanguageBundle(value: unknown): value is LanguageBundle {
  if (!isRecord(value)) {
    return false
  }
  return (
    isSiteLocale(value['code']) &&
    typeof value['name'] === 'string' &&
    typeof value['native_name'] === 'string' &&
    typeof value['bcp47'] === 'string' &&
    isTextDirection(value['dir']) &&
    typeof value['version'] === 'number' &&
    isStringRecord(value['messages'])
  )
}

export function isLanguagePackSummary(value: unknown): value is LanguagePackSummary {
  if (!isRecord(value)) {
    return false
  }
  return (
    isSiteLocale(value['code']) &&
    typeof value['name'] === 'string' &&
    typeof value['native_name'] === 'string' &&
    typeof value['bcp47'] === 'string' &&
    isTextDirection(value['dir']) &&
    typeof value['is_builtin'] === 'boolean' &&
    typeof value['is_enabled'] === 'boolean' &&
    typeof value['is_default'] === 'boolean' &&
    typeof value['key_count'] === 'number' &&
    typeof value['version'] === 'number' &&
    isOptionalString(value['updated_at'])
  )
}

export function isLanguagePackList(value: unknown): value is LanguagePackList {
  if (!isRecord(value)) {
    return false
  }
  return Array.isArray(value['items']) && value['items'].every(isLanguagePackSummary)
}

export function isEmptyPayload(value: unknown): value is undefined {
  return value === null || value === undefined
}

export async function readJsonSafely(response: Response): Promise<unknown> {
  if (response.status === 204 || response.status === 205) {
    return undefined
  }
  const text = await response.text()
  if (text.trim().length === 0) {
    return undefined
  }
  try {
    return JSON.parse(text) as unknown
  } catch {
    return undefined
  }
}

export function toApiError(status: number, payload: unknown): ApiError {
  const problem = parseProblemDetail(payload)
  if (problem !== null) {
    return new ApiError(status, problem.code, problem.message, problem.details)
  }
  return new ApiError(status, 'http_error', `Request failed with HTTP ${status}`)
}
