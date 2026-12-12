import { useState } from 'react'
import { useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../components/FormPage.tsx'
import { FormPageUnavailable } from '../components/FormPageUnavailable.tsx'
import { useManagedCourse } from '../hooks/useCourseFormAccess.ts'
import { useEnrollmentByUserQuery, useEnrollmentMutations } from '../hooks/useEnrollmentQueries.ts'
import type { CourseRole, Enrollment, EnrollmentStatus, UpdateEnrollmentRequest } from '../types.ts'
import {
  getCourseRoleLabel,
  getEnrollmentStatusMeta,
  isCourseRole,
  isEnrollmentStatus,
} from '../utils/format.ts'
import { courseCrumb, courseRoute } from '../utils/routes.ts'

const COURSE_ROLES: readonly CourseRole[] = ['student', 'teacher']
const ENROLLMENT_STATUSES: readonly EnrollmentStatus[] = ['active', 'suspended', 'completed']

interface ParticipantEditFormProps {
  readonly enrollment: Enrollment
  readonly name: string
  readonly breadcrumbs: readonly FormPageCrumb[]
}

/** Saving sends only what differs from `enrollment`, the values the form opened with. */
function ParticipantEditForm({ enrollment, name, breadcrumbs }: ParticipantEditFormProps) {
  const { t, locale } = useI18n()
  const { update } = useEnrollmentMutations(enrollment.course_id)
  const [role, setRole] = useState(enrollment.role_slug)
  const [status, setStatus] = useState(enrollment.status)
  const fallbackPath = courseRoute(enrollment.course_id, 'participants')

  const roleOptions = COURSE_ROLES.map((value) => ({
    value,
    label: getCourseRoleLabel(value, locale),
  }))
  const statusOptions = ENROLLMENT_STATUSES.map((value) => ({
    value,
    label: getEnrollmentStatusMeta(value, locale).label,
  }))

  const submit = async (): Promise<string> => {
    const body: UpdateEnrollmentRequest = {
      ...(role !== enrollment.role_slug ? { role_slug: role } : {}),
      ...(status !== enrollment.status ? { status } : {}),
    }
    if (Object.keys(body).length > 0) {
      await update.mutateAsync({ enrollmentId: enrollment.id, body })
    }
    return fallbackPath
  }

  return (
    <FormPage
      title={t('course.participants.editTitle')}
      description={t('course.participants.editDesc', { name })}
      breadcrumbs={breadcrumbs}
      fallbackPath={fallbackPath}
      isDirty={role !== enrollment.role_slug || status !== enrollment.status}
      submitLabel={t('common.saveChanges')}
      errorByStatus={{
        403: t('course.participants.editForbidden'),
        409: t('course.participants.editConflict'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <div className="grid gap-4 sm:grid-cols-2">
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
        </div>
      )}
    </FormPage>
  )
}

export function ParticipantEditPage() {
  const { t } = useI18n()
  const { courseId = '', userId = '' } = useParams()
  const access = useManagedCourse(courseId)
  const enrollmentQuery = useEnrollmentByUserQuery(courseId, userId)
  const title = t('course.participants.editTitle')
  const fallbackPath = courseRoute(courseId, 'participants')

  // Taken once, from a read made now, so the form never starts from an older
  // cached copy. Later refetches, failed ones included, leave the open form alone.
  const takenFor = `${courseId}/${userId}`
  const [taken, setTaken] = useState<{ readonly for: string; readonly enrollment: Enrollment }>()
  const initial = taken?.for === takenFor ? taken.enrollment : null
  if (
    initial === null &&
    enrollmentQuery.data !== undefined &&
    enrollmentQuery.isFetchedAfterMount &&
    !enrollmentQuery.isError
  ) {
    setTaken({ for: takenFor, enrollment: enrollmentQuery.data })
  }

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        {...access.unavailable}
      />
    )
  }

  const { course } = access
  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(course),
    { label: t('course.tabParticipants'), to: courseRoute(course.id, 'participants') },
  ]

  if (initial === null) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[...breadcrumbs, { label: title }]}
        fallbackPath={fallbackPath}
        error={enrollmentQuery.isError ? enrollmentQuery.error : undefined}
        onRetry={() => void enrollmentQuery.refetch()}
        loadingLabel={t('course.participants.loadingOne')}
        forbidden={{ title: t('formPage.forbiddenTitle'), body: t('course.manage.forbiddenBody') }}
        notFound={{
          title: t('course.participants.notFoundTitle'),
          body: t('course.participants.notFoundBody'),
        }}
      />
    )
  }

  const name = initial.user?.full_name ?? t('course.participants.unavailableAccount')
  return (
    <ParticipantEditForm
      key={initial.id}
      enrollment={initial}
      name={name}
      breadcrumbs={[...breadcrumbs, { label: name }]}
    />
  )
}
