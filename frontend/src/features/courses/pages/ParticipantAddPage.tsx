import { useState } from 'react'
import { useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { SingleCandidateAutocomplete } from '../../cohorts/components/CandidateAutocomplete.tsx'
import { useDebouncedValue } from '../../iam/hooks/useDebouncedValue.ts'
import { FormPage } from '../components/FormPage.tsx'
import { FormPageUnavailable } from '../components/FormPageUnavailable.tsx'
import { useManagedCourse } from '../hooks/useCourseFormAccess.ts'
import {
  useEnrollmentCandidatesQuery,
  useEnrollmentMutations,
} from '../hooks/useEnrollmentQueries.ts'
import type { CourseRole, UserCandidate } from '../types.ts'
import { getCourseRoleLabel, isCourseRole } from '../utils/format.ts'
import { courseCrumb, courseRoute } from '../utils/routes.ts'

const COURSE_ROLES: readonly CourseRole[] = ['student', 'teacher']

interface ParticipantAddFormProps {
  readonly courseId: string
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function ParticipantAddForm({ courseId, breadcrumbs }: ParticipantAddFormProps) {
  const { t, locale } = useI18n()
  const { create } = useEnrollmentMutations(courseId)
  const [search, setSearch] = useState('')
  const debouncedSearch = useDebouncedValue(search, 250)
  const [selected, setSelected] = useState<UserCandidate | null>(null)
  const [role, setRole] = useState<CourseRole>('student')

  const candidatesQuery = useEnrollmentCandidatesQuery(courseId, debouncedSearch)

  const roleOptions = COURSE_ROLES.map((value) => ({
    value,
    label: getCourseRoleLabel(value, locale),
  }))

  const submit = async (): Promise<string> => {
    if (selected === null) {
      throw new ApiError(400, 'validation_failed', t('form.checkMarkedFields'), {
        user_id: t('course.participants.selectCandidatePrompt'),
      })
    }
    await create.mutateAsync({ user_id: selected.id, role_slug: role })
    return courseRoute(courseId, 'participants')
  }

  return (
    <FormPage
      title={t('course.participants.addTitle')}
      description={t('course.participants.addDesc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={courseRoute(courseId, 'participants')}
      isDirty={selected !== null || search.trim() !== '' || role !== 'student'}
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
          <SingleCandidateAutocomplete
            label={t('course.participants.userLabel')}
            placeholder={t('candidates.searchPlaceholder')}
            query={search}
            onQueryChange={setSearch}
            candidates={candidatesQuery.data?.items ?? []}
            total={candidatesQuery.data?.total ?? 0}
            isFetching={candidatesQuery.isFetching}
            error={candidatesQuery.isError ? candidatesQuery.error : null}
            selected={selected}
            onSelect={setSelected}
            fieldError={errors['user_id']}
            required
          />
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
