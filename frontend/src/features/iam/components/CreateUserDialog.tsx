import { useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import type { CreateUserRequest } from '../../../api/types.ts'
import { Button, Dialog, Input, Select } from '../../../components/ui/index.ts'
import type { SelectOption } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useCreateUserMutation, useRolesQuery } from '../hooks/useIamQueries.ts'
import { extractProblemError } from '../utils/formatters.ts'

export interface CreateUserDialogProps {
  readonly open: boolean
  readonly onClose: () => void
  readonly onCreated?: () => void
}

interface CreateUserDialogContentProps {
  readonly onClose: () => void
  readonly onCreated?: () => void
}

function CreateUserDialogContent({ onClose, onCreated }: CreateUserDialogContentProps) {
  const canAssignRoles = useHasCapability('role:assign')
  const rolesQuery = useRolesQuery(canAssignRoles)
  const createMutation = useCreateUserMutation()

  const [fullName, setFullName] = useState('')
  const [username, setUsername] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [roleSlug, setRoleSlug] = useState('')
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})

  const roleOptions = useMemo<readonly SelectOption[]>(() => {
    const items = rolesQuery.data?.items ?? []
    return items.map((role) => ({
      value: role.slug,
      label: `${role.name} (${role.slug})`,
    }))
  }, [rolesQuery.data])

  const handleSubmit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setFormError(null)
    setFieldErrors({})

    const payload: CreateUserRequest = {
      full_name: fullName.trim(),
      username: username.trim(),
      email: email.trim(),
      password,
      ...(canAssignRoles && roleSlug.length > 0 ? { role_slug: roleSlug } : {}),
    }

    try {
      await createMutation.mutateAsync(payload)
      onCreated?.()
      onClose()
    } catch (error: unknown) {
      const parsed = extractProblemError(error, 'Unable to create user.')
      setFormError(parsed.message)
      setFieldErrors(parsed.details)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title="Create user"
      description="Add a new account to elgo-lms. Usernames are normalized to lowercase."
      preventClose={createMutation.isPending}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={createMutation.isPending}>
            Cancel
          </Button>
          <Button
            type="submit"
            form="create-user-form"
            variant="primary"
            loading={createMutation.isPending}
          >
            {createMutation.isPending ? 'Creating…' : 'Create user'}
          </Button>
        </>
      }
    >
      <form
        id="create-user-form"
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
          placeholder="Dr. Nadira Santoso"
          error={fieldErrors['full_name']}
          required
          autoComplete="name"
        />

        <Input
          label="Username"
          name="username"
          value={username}
          onChange={(event) => setUsername(event.target.value)}
          placeholder="nadira.santoso…"
          hint="3–64 characters: letters, digits, dots, underscores, or hyphens."
          error={fieldErrors['username']}
          spellCheck={false}
          required
          autoComplete="username"
        />

        <Input
          label="Email address"
          name="email"
          type="email"
          value={email}
          onChange={(event) => setEmail(event.target.value)}
          placeholder="nadira@university.edu…"
          error={fieldErrors['email']}
          spellCheck={false}
          required
          autoComplete="email"
        />

        <Input
          label="Password"
          name="password"
          type="password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          placeholder="Minimum 8 characters"
          hint="8–128 characters."
          error={fieldErrors['password']}
          required
          autoComplete="new-password"
        />

        <Select
          label="Initial system role (optional)"
          name="role_slug"
          value={roleSlug}
          onChange={(event) => setRoleSlug(event.target.value)}
          options={roleOptions}
          placeholder={
            !canAssignRoles
              ? 'Requires role:assign capability'
              : rolesQuery.isPending
                ? 'Loading roles…'
                : 'No initial role'
          }
          disabled={!canAssignRoles || rolesQuery.isPending || rolesQuery.isError}
          hint={
            !canAssignRoles
              ? 'Your account does not hold the role:assign capability.'
              : rolesQuery.isError
                ? 'Could not load roles list.'
                : 'Assigned in the system context upon account creation.'
          }
          error={fieldErrors['role_slug']}
        />
      </form>
    </Dialog>
  )
}

export function CreateUserDialog({ open, onClose, onCreated }: CreateUserDialogProps) {
  if (!open) {
    return null
  }
  return <CreateUserDialogContent onClose={onClose} onCreated={onCreated} />
}
