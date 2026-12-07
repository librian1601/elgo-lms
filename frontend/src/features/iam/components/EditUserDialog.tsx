import { useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { useNavigate } from 'react-router'
import type { UpdateUserRequest, User } from '../../../api/types.ts'
import { Button, Dialog, Input } from '../../../components/ui/index.ts'
import { endSessionAfterSelfPasswordChange, useAuthStore } from '../../../core/auth/index.ts'
import { getMeApi } from '../api.ts'
import { iamQueryKeys, useUpdateUserMutation } from '../hooks/useIamQueries.ts'
import { extractProblemError } from '../utils/formatters.ts'

export interface EditUserDialogProps {
  readonly user: User | null
  readonly onClose: () => void
}

interface EditUserDialogContentProps {
  readonly user: User
  readonly onClose: () => void
}

function EditUserDialogContent({ user, onClose }: EditUserDialogContentProps) {
  const navigate = useNavigate()
  const client = useQueryClient()
  const currentUser = useAuthStore((state) => state.user)
  const setCurrentUser = useAuthStore((state) => state.setUser)
  const updateMutation = useUpdateUserMutation()
  const activeCheckboxId = useId()

  const isSelf = currentUser !== null && user.id === currentUser.id

  const [fullName, setFullName] = useState(user.full_name)
  const [email, setEmail] = useState(user.email)
  const [isActive, setIsActive] = useState(user.is_active)
  const [password, setPassword] = useState('')
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})

  const handleSubmit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setFormError(null)
    setFieldErrors({})

    const trimmedName = fullName.trim()
    const trimmedEmail = email.trim()
    const hasNewPassword = password.length > 0

    const changes: UpdateUserRequest = {
      ...(trimmedName !== user.full_name ? { full_name: trimmedName } : {}),
      ...(trimmedEmail !== user.email ? { email: trimmedEmail } : {}),
      ...(!isSelf && isActive !== user.is_active ? { is_active: isActive } : {}),
      ...(hasNewPassword ? { password } : {}),
    }

    if (Object.keys(changes).length === 0) {
      onClose()
      return
    }

    try {
      await updateMutation.mutateAsync({ id: user.id, body: changes })

      if (isSelf && hasNewPassword) {
        await endSessionAfterSelfPasswordChange()
        onClose()
        void navigate('/login', { replace: true })
        return
      }

      void client.invalidateQueries({ queryKey: iamQueryKeys.users() })
      void client.invalidateQueries({ queryKey: iamQueryKeys.userDetail(user.id) })

      if (isSelf) {
        try {
          const freshMe = await getMeApi()
          setCurrentUser(freshMe)
        } catch {
          // Non-fatal: sidebar will resync on next navigation or refresh.
        }
      }

      onClose()
    } catch (error: unknown) {
      const parsed = extractProblemError(error, 'Unable to update user.')
      setFormError(parsed.message)
      setFieldErrors(parsed.details)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title="Edit user"
      description={`Update profile and access state for @${user.username}.`}
      preventClose={updateMutation.isPending}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={updateMutation.isPending}>
            Cancel
          </Button>
          <Button
            type="submit"
            form="edit-user-form"
            variant="primary"
            loading={updateMutation.isPending}
          >
            {updateMutation.isPending ? 'Saving…' : 'Save changes'}
          </Button>
        </>
      }
    >
      <form
        id="edit-user-form"
        onSubmit={(event) => {
          void handleSubmit(event)
        }}
        className="space-y-4"
        noValidate
      >
        {formError !== null && (
          <div
            role="alert"
            className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
          >
            {formError}
          </div>
        )}

        <Input
          label="Full name"
          name="full_name"
          value={fullName}
          onChange={(event) => setFullName(event.target.value)}
          error={fieldErrors['full_name']}
          required
          autoComplete="name"
        />

        <Input
          label="Email address"
          name="email"
          type="email"
          value={email}
          onChange={(event) => setEmail(event.target.value)}
          error={fieldErrors['email']}
          spellCheck={false}
          required
          autoComplete="email"
        />

        <div className="space-y-1.5 border-y border-border py-3.5">
          <div className="flex items-center justify-between gap-4">
            <label htmlFor={activeCheckboxId} className="text-sm font-medium text-foreground">
              Account active
            </label>
            <input
              id={activeCheckboxId}
              type="checkbox"
              checked={isActive}
              disabled={isSelf}
              onChange={(event) => setIsActive(event.target.checked)}
              className="h-4 w-4 cursor-pointer accent-primary disabled:cursor-not-allowed disabled:opacity-50"
            />
          </div>
          <p className="text-xs text-text-muted">
            {isSelf
              ? 'You cannot deactivate your own account.'
              : 'Deactivating an account immediately revokes all active sessions.'}
          </p>
        </div>

        <Input
          label="New password (optional)"
          name="password"
          type="password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          placeholder="Leave blank to keep current password"
          hint={
            isSelf
              ? 'Changing your own password immediately ends all active sessions and returns you to sign in.'
              : '8–128 characters. Setting a new password revokes all active sessions for this user.'
          }
          error={fieldErrors['password']}
          autoComplete="new-password"
        />
      </form>
    </Dialog>
  )
}

export function EditUserDialog({ user, onClose }: EditUserDialogProps) {
  if (user === null) {
    return null
  }
  return <EditUserDialogContent key={user.id} user={user} onClose={onClose} />
}
