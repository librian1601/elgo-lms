import type { Enrollment } from '../types.ts'
import type {
  CourseGroup,
  CourseGroupMember,
  CourseGroupMode,
  CreateCourseGroupRequest,
  UpdateCourseGroupRequest,
} from './types.ts'

/** Limits the server enforces, checked here first for a quicker answer. */
export const MAX_GROUP_NAME_LENGTH = 100
export const MAX_GROUP_ID_NUMBER_LENGTH = 100
export const MIN_AUTO_GROUPS = 2
export const MAX_AUTO_GROUPS = 50
export const MAX_AUTO_PREFIX_LENGTH = 97
export const MAX_GROUP_MEMBERS_PER_REQUEST = 500

export interface GroupDraft {
  readonly name: string
  readonly idNumber: string
  readonly description: string
}

export const EMPTY_GROUP_DRAFT: GroupDraft = { name: '', idNumber: '', description: '' }

export function draftFromGroup(group: CourseGroup): GroupDraft {
  return { name: group.name, idNumber: group.id_number ?? '', description: group.description }
}

/** An editor left empty holds a bare paragraph, which means no description. */
function normalizeDescription(html: string): string {
  const text = html.replace(/<[^>]*>/g, '').replace(/&nbsp;/g, ' ').trim()
  return text === '' && !/<(img|video|audio|iframe)\b/i.test(html) ? '' : html
}

export function isGroupDraftDirty(draft: GroupDraft, initial: GroupDraft): boolean {
  return (
    draft.name.trim() !== initial.name.trim() ||
    draft.idNumber.trim() !== initial.idNumber.trim() ||
    normalizeDescription(draft.description) !== normalizeDescription(initial.description)
  )
}

export type GroupDraftErrors = Partial<Record<'name' | 'id_number', 'required' | 'too_long'>>

export function validateGroupDraft(draft: GroupDraft): GroupDraftErrors {
  const errors: GroupDraftErrors = {}
  const name = draft.name.trim()
  if (name === '') {
    errors.name = 'required'
  } else if ([...name].length > MAX_GROUP_NAME_LENGTH) {
    errors.name = 'too_long'
  }
  if ([...draft.idNumber.trim()].length > MAX_GROUP_ID_NUMBER_LENGTH) {
    errors.id_number = 'too_long'
  }
  return errors
}

export function buildCreateGroupRequest(draft: GroupDraft): CreateCourseGroupRequest {
  const idNumber = draft.idNumber.trim()
  const description = normalizeDescription(draft.description)
  return {
    name: draft.name.trim(),
    ...(idNumber !== '' ? { id_number: idNumber } : {}),
    ...(description !== '' ? { description } : {}),
  }
}

/** Only what changed; a cleared code is sent as null, which removes it. */
export function buildUpdateGroupRequest(
  draft: GroupDraft,
  initial: GroupDraft,
): UpdateCourseGroupRequest {
  const body: UpdateCourseGroupRequest = {}
  const name = draft.name.trim()
  if (name !== initial.name.trim()) {
    body.name = name
  }
  const idNumber = draft.idNumber.trim()
  if (idNumber !== initial.idNumber.trim()) {
    body.id_number = idNumber === '' ? null : idNumber
  }
  const description = normalizeDescription(draft.description)
  if (description !== normalizeDescription(initial.description)) {
    body.description = description
  }
  return body
}

export interface AutoAssignDraft {
  readonly namePrefix: string
  readonly groupCount: string
  readonly onlyUngrouped: boolean
}

export type AutoAssignErrors = Partial<
  Record<'name_prefix' | 'group_count', 'required' | 'too_long' | 'out_of_range'>
>

export function validateAutoAssign(draft: AutoAssignDraft): AutoAssignErrors {
  const errors: AutoAssignErrors = {}
  const prefix = draft.namePrefix.trim()
  if (prefix === '') {
    errors.name_prefix = 'required'
  } else if ([...prefix].length > MAX_AUTO_PREFIX_LENGTH) {
    errors.name_prefix = 'too_long'
  }
  const count = Number(draft.groupCount)
  if (draft.groupCount.trim() === '') {
    errors.group_count = 'required'
  } else if (!Number.isInteger(count) || count < MIN_AUTO_GROUPS || count > MAX_AUTO_GROUPS) {
    errors.group_count = 'out_of_range'
  }
  return errors
}

/**
 * The names auto-assign will give, as the server forms them: the prefix as
 * typed (one trailing space kept) followed by the number.
 */
export function autoGroupNames(namePrefix: string, count: number): string[] {
  const trimmed = namePrefix.trim()
  const prefix = /\s$/.test(namePrefix) && trimmed !== '' ? `${trimmed} ` : trimmed
  return Array.from({ length: count }, (_, index) => `${prefix}${index + 1}`)
}

/** The planned names that an existing group already holds, ignoring case. */
export function takenGroupNames(
  names: readonly string[],
  groups: readonly Pick<CourseGroup, 'name'>[],
): string[] {
  const existing = new Set(groups.map((group) => group.name.toLocaleLowerCase()))
  return names.filter((name) => existing.has(name.toLocaleLowerCase()))
}

/**
 * The `?group=` value to send, or undefined for every participant. Before the
 * groups are known the value is trusted; afterwards it must name one of them.
 */
export function resolveGroupFilter(
  raw: string,
  groups: readonly Pick<CourseGroup, 'id'>[] | undefined,
): string | undefined {
  if (raw === '') {
    return undefined
  }
  if (groups === undefined) {
    return raw
  }
  return groups.some((group) => group.id === raw) ? raw : undefined
}

/** A path with `?group_id=` added when a group is chosen. */
export function pathWithGroupId(path: string, groupId: string | undefined): string {
  if (groupId === undefined || groupId === '') {
    return path
  }
  const separator = path.includes('?') ? '&' : '?'
  return `${path}${separator}group_id=${encodeURIComponent(groupId)}`
}

export interface GroupCandidate {
  readonly userId: string
  readonly fullName: string
  readonly username: string
  readonly email?: string
  readonly roleSlug: Enrollment['role_slug']
}

/**
 * The active participants who are not yet in the group, matching the search
 * on name, username or email, ordered by name.
 */
export function groupCandidates(
  participants: readonly Enrollment[],
  members: readonly Pick<CourseGroupMember, 'user_id'>[],
  search: string,
  locale: string,
): GroupCandidate[] {
  const inGroup = new Set(members.map((member) => member.user_id))
  const needle = search.trim().toLocaleLowerCase(locale)
  const collator = new Intl.Collator(locale, { sensitivity: 'base' })
  return participants
    .filter((enrollment) => enrollment.status === 'active' && !inGroup.has(enrollment.user_id))
    .map((enrollment) => ({
      userId: enrollment.user_id,
      fullName: enrollment.user?.full_name ?? enrollment.user_id,
      username: enrollment.user?.username ?? '',
      ...(enrollment.user?.email !== undefined ? { email: enrollment.user.email } : {}),
      roleSlug: enrollment.role_slug,
    }))
    .filter(
      (candidate) =>
        needle === '' ||
        [candidate.fullName, candidate.username, candidate.email ?? ''].some((field) =>
          field.toLocaleLowerCase(locale).includes(needle),
        ),
    )
    .sort(
      (a, b) =>
        collator.compare(a.fullName, b.fullName) ||
        collator.compare(a.username, b.username) ||
        a.userId.localeCompare(b.userId),
    )
}

/** Learners see the participant tab only to reach their groups. */
export function showsGroupsToLearners(mode: CourseGroupMode | undefined): boolean {
  return mode === 'separate' || mode === 'visible'
}

export interface ThreadGroupChoice {
  /** Group ids to offer; '' stands for every participant. */
  readonly options: readonly { readonly value: string; readonly label: string | null }[]
  readonly defaultValue: string
  /** A participant who must post in a group but belongs to none. */
  readonly blocked: boolean
}

/**
 * Where a new discussion may go. Forum managers choose any group or none.
 * Participants post in their own groups; only without a group mode may they
 * post for everyone. A null label is the "every participant" option.
 */
export function threadGroupChoice(
  groups: readonly Pick<CourseGroup, 'id' | 'name' | 'is_member'>[],
  canManageForum: boolean,
  mode: CourseGroupMode,
): ThreadGroupChoice {
  const everyone = { value: '', label: null }
  if (canManageForum) {
    return {
      options: [everyone, ...groups.map((group) => ({ value: group.id, label: group.name }))],
      defaultValue: '',
      blocked: false,
    }
  }
  const mine = groups
    .filter((group) => group.is_member)
    .map((group) => ({ value: group.id, label: group.name }))
  if (mode === 'none') {
    return { options: [everyone, ...mine], defaultValue: '', blocked: false }
  }
  return { options: mine, defaultValue: mine[0]?.value ?? '', blocked: mine.length === 0 }
}

/** A screen path that keeps the chosen group filter (`?group=`) of the screen it leaves. */
export function pathWithGroupParam(path: string, groupId: string | undefined): string {
  if (groupId === undefined || groupId === '') {
    return path
  }
  const separator = path.includes('?') ? '&' : '?'
  return `${path}${separator}group=${encodeURIComponent(groupId)}`
}
