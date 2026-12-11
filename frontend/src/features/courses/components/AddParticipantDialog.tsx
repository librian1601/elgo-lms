import { useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import { Input, Select } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useDebouncedValue } from '../../iam/hooks/useDebouncedValue.ts'
import { useUsersQuery } from '../../iam/hooks/useIamQueries.ts'
import { useEnrollmentMutations } from '../hooks/useEnrollmentQueries.ts'
import type { CourseRole } from '../types.ts'
import { getCourseRoleLabel, isCourseRole } from '../utils/format.ts'
import { FormDialog } from './FormDialog.tsx'

const COURSE_ROLES: readonly CourseRole[] = ['student', 'teacher']

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

interface UserPickerProps {
  readonly value: string
  readonly error: string | undefined
  readonly onChange: (userId: string) => void
}

/** Finds an account by name; needs the system-wide user:read permission. */
function UserSearchPicker({ value, error, onChange }: UserPickerProps) {
  const { t } = useI18n()
  const [search, setSearch] = useState('')
  const debounced = useDebouncedValue(search, 300)
  const usersQuery = useUsersQuery({ search: debounced, limit: 20, offset: 0 })
  const users = usersQuery.data?.items ?? []

  return (
    <>
      <Input
        label={t('course.participants.searchUserLabel')}
        type="search"
        name="user-search"
        value={search}
        onChange={(event) => {
          setSearch(event.target.value)
          onChange('')
        }}
        placeholder={t('course.participants.searchUserPlaceholder')}
        autoComplete="off"
        spellCheck={false}
      />
      <Select
        label={t('course.participants.userLabel')}
        name="user_id"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={
          usersQuery.isFetching
            ? t('course.participants.searchingUsers')
            : users.length === 0
              ? t('course.participants.noUserResults')
              : t('course.participants.userSelectPlaceholder')
        }
        options={users.map((user) => ({
          value: user.id,
          label: `${user.full_name} (@${user.username})${
            user.is_active ? '' : t('course.participants.inactiveSuffix')
          }`,
          disabled: !user.is_active,
        }))}
        hint={
          (usersQuery.data?.total ?? 0) > users.length
            ? t('course.participants.first20Hint')
            : undefined
        }
        error={usersQuery.isError ? t('course.participants.searchUsersFailed') : error}
        required
      />
    </>
  )
}

export interface AddParticipantDialogProps {
  readonly courseId: string
  readonly onClose: () => void
}

export function AddParticipantDialog({ courseId, onClose }: AddParticipantDialogProps) {
  const { t, locale } = useI18n()
  const canSearchUsers = useHasCapability('user:read')
  const { create } = useEnrollmentMutations(courseId)
  const [userId, setUserId] = useState('')
  const [role, setRole] = useState<CourseRole>('student')

  const roleOptions = COURSE_ROLES.map((value) => ({
    value,
    label: getCourseRoleLabel(value, locale),
  }))

  const submit = async () => {
    const id = userId.trim()
    if (!UUID_PATTERN.test(id)) {
      throw new ApiError(400, 'validation_failed', t('form.checkMarkedFields'), {
        user_id: canSearchUsers
          ? t('course.participants.selectUserPrompt')
          : t('course.participants.userIdInvalid'),
      })
    }
    await create.mutateAsync({ user_id: id, role_slug: role })
  }

  return (
    <FormDialog
      title={t('course.participants.addTitle')}
      submitLabel={t('course.participants.addSubmit')}
      pendingLabel={t('course.participants.adding')}
      errorByStatus={{
        403: t('course.participants.addForbidden'),
        409: t('course.participants.addConflict'),
      }}
      onSubmit={submit}
      onClose={onClose}
    >
      {(errors) => (
        <>
          {canSearchUsers ? (
            <UserSearchPicker value={userId} error={errors['user_id']} onChange={setUserId} />
          ) : (
            <Input
              label={t('course.participants.userIdLabel')}
              name="user_id"
              value={userId}
              onChange={(event) => setUserId(event.target.value)}
              hint={t('course.participants.userIdHint')}
              error={errors['user_id']}
              autoComplete="off"
              spellCheck={false}
              required
            />
          )}
          <Select
            label={t('course.participants.colRole')}
            name="role_slug"
            value={role}
            onChange={(event) => {
              if (isCourseRole(event.target.value)) {
                setRole(event.target.value)
              }
            }}
            options={roleOptions}
            error={errors['role_slug']}
          />
        </>
      )}
    </FormDialog>
  )
}
