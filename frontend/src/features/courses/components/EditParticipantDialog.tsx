import { useState } from 'react'
import { Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useEnrollmentMutations } from '../hooks/useEnrollmentQueries.ts'
import type { CourseRole, Enrollment, EnrollmentStatus, UpdateEnrollmentRequest } from '../types.ts'
import {
  getCourseRoleLabel,
  getEnrollmentStatusMeta,
  isCourseRole,
  isEnrollmentStatus,
} from '../utils/format.ts'
import { FormDialog } from './FormDialog.tsx'

const COURSE_ROLES: readonly CourseRole[] = ['student', 'teacher']
const ENROLLMENT_STATUSES: readonly EnrollmentStatus[] = ['active', 'suspended', 'completed']

export interface EditParticipantDialogProps {
  readonly enrollment: Enrollment
  readonly name: string
  readonly onClose: () => void
}

export function EditParticipantDialog({ enrollment, name, onClose }: EditParticipantDialogProps) {
  const { t, locale } = useI18n()
  const { update } = useEnrollmentMutations(enrollment.course_id)
  const [role, setRole] = useState(enrollment.role_slug)
  const [status, setStatus] = useState(enrollment.status)

  const roleOptions = COURSE_ROLES.map((value) => ({
    value,
    label: getCourseRoleLabel(value, locale),
  }))
  const statusOptions = ENROLLMENT_STATUSES.map((value) => ({
    value,
    label: getEnrollmentStatusMeta(value, locale).label,
  }))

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
      title={t('course.participants.editTitle')}
      description={name}
      size="sm"
      submitLabel={t('common.saveChanges')}
      errorByStatus={{
        403: t('course.participants.editForbidden'),
        409: t('course.participants.editConflict'),
      }}
      onSubmit={submit}
      onClose={onClose}
    >
      {(errors) => (
        <>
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
          <Select
            label={t('course.participants.colStatus')}
            name="status"
            value={status}
            onChange={(event) => {
              if (isEnrollmentStatus(event.target.value)) {
                setStatus(event.target.value)
              }
            }}
            options={statusOptions}
            error={errors['status']}
          />
        </>
      )}
    </FormDialog>
  )
}
