import { useState } from 'react'
import { Select } from '../../../components/ui/index.ts'
import { useEnrollmentMutations } from '../hooks/useEnrollmentQueries.ts'
import type { Enrollment, UpdateEnrollmentRequest } from '../types.ts'
import {
  ENROLLMENT_STATUS,
  isCourseRole,
  isEnrollmentStatus,
  ROLE_LABELS,
} from '../utils/format.ts'
import { FormDialog } from './FormDialog.tsx'

const ROLE_OPTIONS = Object.entries(ROLE_LABELS).map(([value, label]) => ({ value, label }))
const STATUS_OPTIONS = Object.entries(ENROLLMENT_STATUS).map(([value, { label }]) => ({
  value,
  label,
}))

export interface EditParticipantDialogProps {
  readonly enrollment: Enrollment
  readonly name: string
  readonly onClose: () => void
}

export function EditParticipantDialog({ enrollment, name, onClose }: EditParticipantDialogProps) {
  const { update } = useEnrollmentMutations(enrollment.course_id)
  const [role, setRole] = useState(enrollment.role_slug)
  const [status, setStatus] = useState(enrollment.status)

  const submit = async () => {
    const body: UpdateEnrollmentRequest = {
      ...(role !== enrollment.role_slug ? { role_slug: role } : {}),
      ...(status !== enrollment.status ? { status } : {}),
    }
    if (Object.keys(body).length > 0) {
      await update.mutateAsync({ enrollmentId: enrollment.id, body })
    }
  }

  return (
    <FormDialog
      title="Ubah peserta"
      description={name}
      size="sm"
      submitLabel="Simpan perubahan"
      errorByStatus={{
        403: 'Anda tidak berwenang mengubah peserta.',
        409: 'Perubahan ditolak, kemungkinan karena kuota kelas sudah penuh.',
      }}
      onSubmit={submit}
      onClose={onClose}
    >
      {(errors) => (
        <>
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
          <Select
            label="Status"
            name="status"
            value={status}
            onChange={(event) => {
              if (isEnrollmentStatus(event.target.value)) {
                setStatus(event.target.value)
              }
            }}
            options={STATUS_OPTIONS}
            error={errors['status']}
          />
        </>
      )}
    </FormDialog>
  )
}
