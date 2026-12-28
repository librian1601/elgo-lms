import type {
  AuthMethod,
  CreateUserRequest,
  EmailVisibility,
  SiteLocale,
  UpdateAccountProfileRequest,
  UpdateUserRequest,
  UserDetail,
} from '../../../api/types.ts'
import { hasChanges } from '../../courses/utils/changes.ts'

export const DEFAULT_TIMEZONE = 'Asia/Jakarta'
export const DEFAULT_EMAIL_VISIBILITY: EmailVisibility = 'course_participants'

/** The profile's text fields that the user may edit on their own profile too. */
export const PROFILE_TEXT_FIELDS = [
  'city',
  'country',
  'timezone',
  'description',
  'first_name_phonetic',
  'last_name_phonetic',
  'middle_name',
  'alternate_name',
  'institution',
  'department',
  'phone',
  'mobile_phone',
  'address',
] as const

export type ProfileTextField = (typeof PROFILE_TEXT_FIELDS)[number]
export type ProfileText = Readonly<Record<ProfileTextField, string>>

/** Fields that are kept as written: rich text, where spaces are content. */
const UNTRIMMED: ReadonlySet<ProfileTextField> = new Set(['description'])

/** What the user forms edit, for an administrator and for the user alike. */
export interface UserDraft {
  readonly username: string
  readonly authMethod: AuthMethod
  readonly suspended: boolean
  readonly generatePassword: boolean
  readonly notifyUser: boolean
  /** Empty keeps the current password when editing. */
  readonly password: string
  readonly forcePasswordChange: boolean
  readonly firstName: string
  readonly lastName: string
  readonly email: string
  readonly emailVisibility: EmailVisibility
  readonly preferredLanguage: SiteLocale
  readonly profile: ProfileText
  readonly idNumber: string
  readonly interests: readonly string[]
  readonly avatarDescription: string
  /** A new picture to upload after saving. */
  readonly avatarFile: File | null
  readonly deleteAvatar: boolean
  readonly roleSlug: string
}

/** Merges changes into the draft; a function reads the latest draft first. */
export type DraftChange = (
  changes: Partial<UserDraft> | ((current: UserDraft) => Partial<UserDraft>),
) => void

const EMPTY_PROFILE: ProfileText = {
  city: '',
  country: '',
  timezone: DEFAULT_TIMEZONE,
  description: '',
  first_name_phonetic: '',
  last_name_phonetic: '',
  middle_name: '',
  alternate_name: '',
  institution: '',
  department: '',
  phone: '',
  mobile_phone: '',
  address: '',
}

export function emptyDraft(language: SiteLocale): UserDraft {
  return {
    username: '',
    authMethod: 'manual',
    suspended: false,
    generatePassword: false,
    notifyUser: false,
    password: '',
    forcePasswordChange: false,
    firstName: '',
    lastName: '',
    email: '',
    emailVisibility: DEFAULT_EMAIL_VISIBILITY,
    preferredLanguage: language,
    profile: EMPTY_PROFILE,
    idNumber: '',
    interests: [],
    avatarDescription: '',
    avatarFile: null,
    deleteAvatar: false,
    roleSlug: '',
  }
}

export function draftOf(user: UserDetail): UserDraft {
  const profile = Object.fromEntries(
    PROFILE_TEXT_FIELDS.map((field) => [field, user.profile[field]]),
  ) as Record<ProfileTextField, string>
  return {
    username: user.username,
    authMethod: user.auth_method,
    suspended: user.suspended,
    generatePassword: false,
    notifyUser: false,
    password: '',
    forcePasswordChange: user.force_password_change,
    firstName: user.first_name,
    lastName: user.last_name,
    email: user.email,
    emailVisibility: user.email_visibility,
    preferredLanguage: user.profile.preferred_language,
    profile,
    idNumber: user.profile.id_number,
    interests: user.profile.interests,
    avatarDescription: user.avatar_description ?? '',
    avatarFile: null,
    deleteAvatar: false,
    roleSlug: '',
  }
}

export function isExternalAuthMethod(method: AuthMethod): boolean {
  return method === 'oauth2' || method === 'oidc' || method === 'ldap' || method === 'cas'
}

export function isStrictExternalAuthMethod(method: AuthMethod): boolean {
  return method === 'oidc' || method === 'ldap' || method === 'cas'
}

/**
 * Whether the account has, or is about to get, a password to change. External
 * directory/SSO accounts (`oidc`, `ldap`, `cas`) and `nologin` never use local
 * password changes; Google (`oauth2`) has none unless explicitly set here.
 */
export function canForcePasswordChange(draft: UserDraft, initial: UserDraft | null): boolean {
  switch (draft.authMethod) {
    case 'nologin':
    case 'oidc':
    case 'ldap':
    case 'cas':
      return false
    case 'oauth2':
      return (
        draft.generatePassword ||
        draft.password !== '' ||
        (initial?.authMethod === 'oauth2' && initial.forcePasswordChange)
      )
    default:
      return true
  }
}

/** The choice as it is saved: the server refuses it for an account without a password. */
export function forcesPasswordChange(draft: UserDraft, initial: UserDraft | null): boolean {
  return (
    draft.forcePasswordChange &&
    (!isExternalAuthMethod(draft.authMethod) || canForcePasswordChange(draft, initial))
  )
}

/** Whether the form differs from what it started with; interests by content. */
export function isDraftDirty(draft: UserDraft, initial: UserDraft): boolean {
  return hasChanges(
    { ...draft, interests: draft.interests.join('\n') },
    { ...initial, interests: initial.interests.join('\n') },
  )
}

function profileValue(profile: ProfileText, field: ProfileTextField): string {
  return UNTRIMMED.has(field) ? profile[field] : profile[field].trim()
}

function sameList(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((item, index) => item === b[index])
}

/** The account's new values as a create request, every field included. */
export function createRequest(draft: UserDraft, withRole: boolean): CreateUserRequest {
  const body: CreateUserRequest = {
    username: draft.username.trim(),
    email: draft.email.trim(),
    first_name: draft.firstName.trim(),
    last_name: draft.lastName.trim(),
    auth_method: draft.authMethod,
    suspended: draft.suspended,
    force_password_change: forcesPasswordChange(draft, null),
    email_visibility: draft.emailVisibility,
    preferred_language: draft.preferredLanguage,
    id_number: draft.idNumber.trim(),
    interests: [...draft.interests],
    avatar_description: draft.avatarDescription.trim(),
  }
  for (const field of PROFILE_TEXT_FIELDS) {
    body[field] = profileValue(draft.profile, field)
  }
  if (draft.generatePassword) {
    body.generate_password = true
    body.notify_user = draft.notifyUser
  } else if (draft.password !== '') {
    body.password = draft.password
  }
  if (withRole && draft.roleSlug !== '') {
    body.role_slug = draft.roleSlug
  }
  return body
}

/** The fields both the administrators' and the user's own form can change. */
function profileChanges(
  draft: UserDraft,
  initial: UserDraft,
): UpdateAccountProfileRequest {
  const body: UpdateAccountProfileRequest = {}
  const firstName = draft.firstName.trim()
  const lastName = draft.lastName.trim()
  const avatarDescription = draft.avatarDescription.trim()
  if (firstName !== initial.firstName) {
    body.first_name = firstName
  }
  if (lastName !== initial.lastName) {
    body.last_name = lastName
  }
  if (draft.emailVisibility !== initial.emailVisibility) {
    body.email_visibility = draft.emailVisibility
  }
  if (avatarDescription !== initial.avatarDescription) {
    body.avatar_description = avatarDescription
  }
  if (draft.preferredLanguage !== initial.preferredLanguage) {
    body.preferred_language = draft.preferredLanguage
  }
  for (const field of PROFILE_TEXT_FIELDS) {
    const value = profileValue(draft.profile, field)
    if (value !== initial.profile[field]) {
      body[field] = value
    }
  }
  if (!sameList(draft.interests, initial.interests)) {
    body.interests = [...draft.interests]
  }
  return body
}

/**
 * Only what changed, so that a field someone else edited meanwhile is not
 * written back with the value the form was opened with.
 */
export function updateRequest(draft: UserDraft, initial: UserDraft): UpdateUserRequest {
  const body: UpdateUserRequest = profileChanges(draft, initial)
  const email = draft.email.trim()
  const idNumber = draft.idNumber.trim()
  if (email !== initial.email) {
    body.email = email
  }
  if (idNumber !== initial.idNumber) {
    body.id_number = idNumber
  }
  if (draft.authMethod !== initial.authMethod) {
    body.auth_method = draft.authMethod
  }
  if (draft.suspended !== initial.suspended) {
    body.suspended = draft.suspended
  }
  const forced = forcesPasswordChange(draft, initial)
  if (forced !== initial.forcePasswordChange) {
    body.force_password_change = forced
  }
  if (draft.password !== '') {
    body.password = draft.password
  }
  return body
}

/** The user's own changes: never their sign-in, status, email or id number. */
export function accountRequest(draft: UserDraft, initial: UserDraft): UpdateAccountProfileRequest {
  return profileChanges(draft, initial)
}

export function isEmptyRequest(body: object): boolean {
  return Object.keys(body).length === 0
}
