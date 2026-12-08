import { useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import { Input, Select } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useDebouncedValue } from '../../iam/hooks/useDebouncedValue.ts'
import { useUsersQuery } from '../../iam/hooks/useIamQueries.ts'
import { useEnrollmentMutations } from '../hooks/useEnrollmentQueries.ts'
import type { CourseRole } from '../types.ts'
import { isCourseRole, ROLE_LABELS } from '../utils/format.ts'
import { FormDialog } from './FormDialog.tsx'

const ROLE_OPTIONS = Object.entries(ROLE_LABELS).map(([value, label]) => ({ value, label }))

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

interface UserPickerProps {
  readonly value: string
  readonly error: string | undefined
  readonly onChange: (userId: string) => void
}

/** Finds an account by name; needs the system-wide user:read permission. */
function UserSearchPicker({ value, error, onChange }: UserPickerProps) {
  const [search, setSearch] = useState('')
  const debounced = useDebouncedValue(search, 300)
  const usersQuery = useUsersQuery({ search: debounced, limit: 20, offset: 0 })
  const users = usersQuery.data?.items ?? []

  return (
    <>
      <Input
        label="Cari pengguna"
        type="search"
        name="user-search"
        value={search}
        onChange={(event) => {
          setSearch(event.target.value)
          onChange('')
        }}
        placeholder="Nama, username, atau email…"
        autoComplete="off"
        spellCheck={false}
      />
      <Select
        label="Pengguna"
        name="user_id"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={
          usersQuery.isFetching
            ? 'Mencari…'
            : users.length === 0
              ? 'Tidak ada pengguna yang cocok'
              : 'Pilih pengguna…'
        }
        options={users.map((user) => ({
          value: user.id,
          label: `${user.full_name} (@${user.username})${user.is_active ? '' : ', nonaktif'}`,
          disabled: !user.is_active,
        }))}
        hint={
          (usersQuery.data?.total ?? 0) > users.length
            ? 'Hanya 20 hasil pertama. Persempit pencarian.'
            : undefined
        }
        error={usersQuery.isError ? 'Daftar pengguna gagal dimuat.' : error}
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
  const canSearchUsers = useHasCapability('user:read')
  const { create } = useEnrollmentMutations(courseId)
  const [userId, setUserId] = useState('')
  const [role, setRole] = useState<CourseRole>('student')

  const submit = async () => {
    const id = userId.trim()
    if (!UUID_PATTERN.test(id)) {
      throw new ApiError(400, 'validation_failed', 'Periksa isian yang ditandai.', {
        user_id: canSearchUsers ? 'Pilih pengguna.' : 'Isi ID pengguna yang lengkap.',
      })
    }
    await create.mutateAsync({ user_id: id, role_slug: role })
  }

  return (
    <FormDialog
      title="Tambah Peserta Manual"
      submitLabel="Tambah peserta"
      pendingLabel="Menambahkan…"
      errorByStatus={{
        403: 'Anda tidak berwenang menambah peserta.',
        409: 'Pengguna ini sudah terdaftar, atau kuota kelas sudah penuh.',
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
              label="ID pengguna"
              name="user_id"
              value={userId}
              onChange={(event) => setUserId(event.target.value)}
              hint="Akun Anda tidak dapat mencari pengguna. Minta ID-nya kepada administrator."
              error={errors['user_id']}
              autoComplete="off"
              spellCheck={false}
              required
            />
          )}
          <Select
            label="Peran"
            name="role_slug"
            value={role}
            onChange={(event) => {
              if (isCourseRole(event.target.value)) {
                setRole(event.target.value)
              }
            }}
            options={ROLE_OPTIONS}
            error={errors['role_slug']}
          />
        </>
      )}
    </FormDialog>
  )
}
