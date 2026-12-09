import { useState } from 'react'
import type { User } from '../../../api/types.ts'
import { Button, Dialog } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useDeleteUserMutation } from '../hooks/useIamQueries.ts'
import { extractProblemError } from '../utils/formatters.ts'

export interface DeleteUserDialogProps {
  readonly user: User | null
  readonly onClose: () => void
  readonly onDeleted?: () => void
}

interface DeleteUserDialogContentProps {
  readonly user: User
  readonly onClose: () => void
  readonly onDeleted?: () => void
}

function DeleteUserDialogContent({ user, onClose, onDeleted }: DeleteUserDialogContentProps) {
  const { t } = useI18n()
  const deleteMutation = useDeleteUserMutation()
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const handleConfirm = async (): Promise<void> => {
    setErrorMessage(null)
    try {
      await deleteMutation.mutateAsync(user.id)
      onDeleted?.()
      onClose()
    } catch (error: unknown) {
      setErrorMessage(extractProblemError(error, t('users.delete.error')).message)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('users.delete.title')}
      size="sm"
      preventClose={deleteMutation.isPending}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={deleteMutation.isPending}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="danger"
            loading={deleteMutation.isPending}
            onClick={() => {
              void handleConfirm()
            }}
          >
            {deleteMutation.isPending ? t('common.deleting') : t('users.delete.submit')}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {errorMessage !== null && (
          <div
            role="alert"
            className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
          >
            {errorMessage}
          </div>
        )}

        <div className="space-y-3 text-sm text-foreground">
          <p>
            {t('users.delete.confirmPrefix')}{' '}
            <span className="font-semibold">{user.full_name}</span>?
          </p>
          <dl className="space-y-1 border-y border-border py-3 text-xs">
            <div className="flex items-center justify-between gap-4">
              <dt className="text-text-muted">{t('users.colUsername')}</dt>
              <dd className="text-foreground">@{user.username}</dd>
            </div>
            <div className="flex items-center justify-between gap-4">
              <dt className="text-text-muted">{t('users.colEmail')}</dt>
              <dd className="text-foreground">{user.email}</dd>
            </div>
          </dl>
          <p className="text-xs text-text-muted">{t('users.delete.warning')}</p>
        </div>
      </div>
    </Dialog>
  )
}

export function DeleteUserDialog({ user, onClose, onDeleted }: DeleteUserDialogProps) {
  if (user === null) {
    return null
  }
  return <DeleteUserDialogContent key={user.id} user={user} onClose={onClose} onDeleted={onDeleted} />
}
