import { useState } from 'react'
import { useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Input, Select } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useDebouncedValue } from '../../iam/hooks/useDebouncedValue.ts'
import { useUsersQuery } from '../../iam/hooks/useIamQueries.ts'
import { FormPage } from '../components/FormPage.tsx'
import { FormPageUnavailable } from '../components/FormPageUnavailable.tsx'
import { useManagedCourse } from '../hooks/useCourseFormAccess.ts'
import { useEnrollmentMutations } from '../hooks/useEnrollmentQueries.ts'
import type { CourseRole } from '../types.ts'
import { getCourseRoleLabel, isCourseRole } from '../utils/format.ts'
import { courseCrumb, courseRoute } from '../utils/routes.ts'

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

interface ParticipantAddFormProps {
  readonly courseId: string
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function ParticipantAddForm({ courseId, breadcrumbs }: ParticipantAddFormProps) {
  const { t, locale } = useI18n()
  const canSearchUsers = useHasCapability('user:read')
  const { create } = useEnrollmentMutations(courseId)
  const [userId, setUserId] = useState('')
  const [role, setRole] = useState<CourseRole>('student')

  const roleOptions = COURSE_ROLES.map((value) => ({
    value,
    label: getCourseRoleLabel(value, locale),
  }))

  const submit = async (): Promise<string> => {
    const id = userId.trim()
    if (!UUID_PATTERN.test(id)) {
      throw new ApiError(400, 'validation_failed', t('form.checkMarkedFields'), {
        user_id: canSearchUsers
          ? t('course.participants.selectUserPrompt')
          : t('course.participants.userIdInvalid'),
      })
    }
    await create.mutateAsync({ user_id: id, role_slug: role })
    return courseRoute(courseId, 'participants')
  }

  return (
    <FormPage
      title={t('course.participants.addTitle')}
      description={t('course.participants.addDesc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={courseRoute(courseId, 'participants')}
      isDirty={userId !== '' || role !== 'student'}
      submitLabel={t('course.participants.addSubmit')}
      pendingLabel={t('course.participants.adding')}
      errorByStatus={{
        403: t('course.participants.addForbidden'),
        409: t('course.participants.addConflict'),
      }}
      onSubmit={submit}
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
          <div className="sm:max-w-xs">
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
          </div>
        </>
      )}
    </FormPage>
  )
}

export function ParticipantAddPage() {
  const { t } = useI18n()
  const { courseId = '' } = useParams()
  const access = useManagedCourse(courseId)
  const title = t('course.participants.addTitle')

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={courseRoute(courseId, 'participants')}
        {...access.unavailable}
      />
    )
  }

  const { course } = access
  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(course),
    { label: t('course.tabParticipants'), to: courseRoute(course.id, 'participants') },
    { label: title },
  ]

  return <ParticipantAddForm key={course.id} courseId={course.id} breadcrumbs={breadcrumbs} />
}
