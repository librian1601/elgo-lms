import type {
  Cohort,
  CohortScope,
  CreateCohortRequest,
  UpdateCohortRequest,
} from '../types.ts'

export interface CohortDraft {
  readonly name: string
  readonly idNumber: string
  readonly description: string
  readonly scope: CohortScope
  readonly categoryId: string
  readonly visible: boolean
}

export const EMPTY_COHORT_DRAFT: CohortDraft = {
  name: '',
  idNumber: '',
  description: '',
  scope: 'system',
  categoryId: '',
  visible: true,
}

export function draftFromCohort(cohort: Cohort): CohortDraft {
  return {
    name: cohort.name,
    idNumber: cohort.id_number ?? '',
    description: cohort.description,
    scope: cohort.scope,
    categoryId: cohort.category_id ?? '',
    visible: cohort.visible,
  }
}

export function isCohortDraftDirty(draft: CohortDraft, initial: CohortDraft): boolean {
  return (
    draft.name !== initial.name ||
    draft.idNumber !== initial.idNumber ||
    draft.description !== initial.description ||
    draft.scope !== initial.scope ||
    draft.categoryId !== initial.categoryId ||
    draft.visible !== initial.visible
  )
}

export type CohortValidationErrorKey = 'name_required' | 'category_required'

export function validateCohortDraft(
  draft: CohortDraft,
): Readonly<Partial<Record<'name' | 'category_id', CohortValidationErrorKey>>> {
  const errors: Partial<Record<'name' | 'category_id', CohortValidationErrorKey>> = {}
  if (draft.name.trim() === '') {
    errors.name = 'name_required'
  }
  if (draft.scope === 'category' && draft.categoryId.trim() === '') {
    errors.category_id = 'category_required'
  }
  return errors
}

export function buildCreateCohortRequest(draft: CohortDraft): CreateCohortRequest {
  const name = draft.name.trim()
  const idNumber = draft.idNumber.trim()
  return {
    name,
    ...(idNumber !== '' ? { id_number: idNumber } : {}),
    description: draft.description,
    scope: draft.scope,
    ...(draft.scope === 'category' ? { category_id: draft.categoryId } : {}),
    visible: draft.visible,
  }
}

export function buildUpdateCohortRequest(
  draft: CohortDraft,
  original: Cohort,
): UpdateCohortRequest {
  const name = draft.name.trim()
  const idNumber = draft.idNumber.trim()
  const originalIdNumber = original.id_number ?? ''
  const originalCategoryId = original.category_id ?? ''
  const nextCategoryId = draft.scope === 'category' ? draft.categoryId : ''

  const body: UpdateCohortRequest = {}
  if (name !== original.name) {
    body.name = name
  }
  if (idNumber !== originalIdNumber) {
    body.id_number = idNumber === '' ? null : idNumber
  }
  if (draft.description !== original.description) {
    body.description = draft.description
  }
  if (draft.scope !== original.scope) {
    body.scope = draft.scope
    body.category_id = draft.scope === 'category' ? draft.categoryId : null
  } else if (nextCategoryId !== originalCategoryId) {
    body.category_id = nextCategoryId === '' ? null : nextCategoryId
  }
  if (draft.visible !== original.visible) {
    body.visible = draft.visible
  }
  return body
}

/** Pure initials fallback for user avatars (at most 2 characters). */
export function userInitials(fullName: string, username: string): string {
  const parts = fullName.trim().split(/\s+/).filter(Boolean)
  if (parts.length >= 2) {
    const first = parts[0]?.[0] ?? ''
    const last = parts[parts.length - 1]?.[0] ?? ''
    return `${first}${last}`.toUpperCase()
  }
  const source = parts[0] ?? username.trim()
  return source.slice(0, 2).toUpperCase() || '?'
}
