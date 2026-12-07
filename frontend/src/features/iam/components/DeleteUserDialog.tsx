import { useState } from 'react'
import type { User } from '../../../api/types.ts'
import { Button, Dialog } from '../../../components/ui/index.ts'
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
  const deleteMutation = useDeleteUserMutation()
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const handleConfirm = async (): Promise<void> => {
    setErrorMessage(null)
    try {
      await deleteMutation.mutateAsync(user.id)
      onDeleted?.()
      onClose()
    } catch (error: unknown) {
      setErrorMessage(extractProblemError(error, 'Unable to delete user.').message)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title="Delete user"
      size="sm"
      preventClose={deleteMutation.isPending}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={deleteMutation.isPending}>
            Cancel
          </Button>
          <Button
            variant="danger"
            loading={deleteMutation.isPending}
            onClick={() => {
              void handleConfirm()
            }}
          >
            {deleteMutation.isPending ? 'Deleting…' : 'Delete user'}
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
            Are you sure you want to soft-delete{' '}
            <span className="font-semibold">{user.full_name}</span>?
          </p>
          <dl className="space-y-1 border-y border-border py-3 text-xs">
            <div className="flex items-center justify-between gap-4">
              <dt className="text-text-muted">Username</dt>
              <dd className="font-mono text-foreground">@{user.username}</dd>
            </div>
            <div className="flex items-center justify-between gap-4">
              <dt className="text-text-muted">Email</dt>
              <dd className="text-foreground">{user.email}</dd>
            </div>
          </dl>
          <p className="text-xs text-text-muted">
            This removes the account from active listings and immediately ends all of their active
            sessions.
          </p>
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
