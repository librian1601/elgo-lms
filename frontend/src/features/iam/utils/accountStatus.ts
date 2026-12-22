import type { User } from '../../../api/types.ts'
import type { TranslationKey } from '../../../core/i18n/locales/id.ts'

export interface AccountStatus {
  readonly labelKey: TranslationKey
  readonly tone: 'success' | 'warning' | 'danger' | 'neutral'
  /** Somebody has to act on it, so it stands out as a badge. */
  readonly actionable: boolean
}

/** The one state of an account that matters most, for the user list. */
export function accountStatus(
  user: Pick<User, 'approval_status' | 'email_verified' | 'suspended'>,
): AccountStatus {
  if (user.approval_status === 'pending') {
    return { labelKey: 'users.statusPending', tone: 'warning', actionable: true }
  }
  if (user.approval_status === 'rejected') {
    return { labelKey: 'users.statusRejected', tone: 'danger', actionable: false }
  }
  if (user.suspended) {
    return { labelKey: 'common.inactive', tone: 'neutral', actionable: false }
  }
  if (!user.email_verified) {
    return { labelKey: 'users.statusUnverified', tone: 'neutral', actionable: false }
  }
  return { labelKey: 'common.active', tone: 'success', actionable: false }
}

const APPROVAL_FAILURES: Readonly<Record<string, TranslationKey>> = {
  approval_not_pending: 'users.approval.alreadyDecided',
  email_not_verified: 'users.approval.unverified',
  not_found: 'users.approval.gone',
}

/** Undefined for a failure without wording of its own here. */
export function approvalFailureKey(code: string): TranslationKey | undefined {
  return Object.hasOwn(APPROVAL_FAILURES, code) ? APPROVAL_FAILURES[code] : undefined
}
