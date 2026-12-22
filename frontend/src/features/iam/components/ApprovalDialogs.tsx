import { useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import type { User, UserApprovalResponse } from '../../../api/types.ts'
import { Button, Dialog, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import { useApproveUserMutation, useRejectUserMutation } from '../hooks/useIamQueries.ts'
import { approvalFailureKey } from '../utils/accountStatus.ts'

const MAX_REASON_LENGTH = 500

interface DecisionDialogProps {
  readonly user: User
  readonly onClose: () => void
  readonly onDecided: (result: UserApprovalResponse) => void
  /** The account changed meanwhile, so there is nothing left to decide here. */
  readonly onOutdated: (messageKey: TranslationKey) => void
}

function outdatedKey(cause: unknown): TranslationKey | undefined {
  return cause instanceof ApiError ? approvalFailureKey(cause.code) : undefined
}

function ErrorNotice({ message }: { readonly message: string }) {
  return (
    <div
      role="alert"
      className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
    >
      {message}
    </div>
  )
}

/** Asks before approving an account whose owner never confirmed the email address. */
export function ApproveUnverifiedDialog({ user, onClose, onDecided, onOutdated }: DecisionDialogProps) {
  const { t, locale } = useI18n()
  const approve = useApproveUserMutation()
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const confirm = async (): Promise<void> => {
    setErrorMessage(null)
    try {
      onDecided(await approve.mutateAsync({ id: user.id, verifyEmail: true }))
    } catch (cause: unknown) {
      const outdated = outdatedKey(cause)
      if (outdated !== undefined) {
        onOutdated(outdated)
        return
      }
      setErrorMessage(toFormError(cause, {}, {}, locale).message)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('users.approve.title')}
      size="sm"
      preventClose={approve.isPending}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={approve.isPending}>
            {t('common.cancel')}
          </Button>
          <Button variant="primary" loading={approve.isPending} onClick={() => void confirm()}>
            {approve.isPending ? t('users.approving') : t('users.approve.submit')}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {errorMessage !== null && <ErrorNotice message={errorMessage} />}
        <p className="break-words text-sm text-foreground">
          {t('users.approve.body', { name: user.full_name, email: user.email })}
        </p>
      </div>
    </Dialog>
  )
}

/** Turns a registration down, with a reason if the administrator gives one. */
export function RejectUserDialog({ user, onClose, onDecided, onOutdated }: DecisionDialogProps) {
  const { t, locale } = useI18n()
  const reject = useRejectUserMutation()
  const [reason, setReason] = useState('')
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const [fields, setFields] = useState<Readonly<Record<string, string>>>(NO_FIELD_ERRORS)

  const confirm = async (): Promise<void> => {
    setErrorMessage(null)
    setFields(NO_FIELD_ERRORS)
    try {
      onDecided(await reject.mutateAsync({ id: user.id, reason: reason.trim() }))
    } catch (cause: unknown) {
      const outdated = outdatedKey(cause)
      if (outdated !== undefined) {
        onOutdated(outdated)
        return
      }
      const error = toFormError(cause, {}, {}, locale)
      setErrorMessage(error.message)
      setFields(error.fields)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('users.reject.title')}
      size="sm"
      preventClose={reject.isPending}
      closeOnBackdrop={reason === ''}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={reject.isPending}>
            {t('common.cancel')}
          </Button>
          <Button variant="danger" loading={reject.isPending} onClick={() => void confirm()}>
            {reject.isPending ? t('users.rejecting') : t('users.reject.submit')}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {errorMessage !== null && <ErrorNotice message={errorMessage} />}
        <p className="break-words text-sm text-foreground">
          {t('users.reject.body', { name: user.full_name, username: user.username })}
        </p>
        <Textarea
          label={t('users.reject.reason')}
          name="reason"
          value={reason}
          onChange={(event) => setReason(event.target.value)}
          placeholder={t('users.reject.reasonPlaceholder')}
          hint={user.email_verified ? t('users.reject.reasonHint') : t('users.reject.noEmailHint')}
          error={fields['reason']}
          maxLength={MAX_REASON_LENGTH}
          rows={4}
        />
      </div>
    </Dialog>
  )
}
