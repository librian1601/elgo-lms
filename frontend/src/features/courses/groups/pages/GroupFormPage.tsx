import { useState } from 'react'
import { useParams } from 'react-router'
import { ApiError } from '../../../../api/types.ts'
import { RichTextEditor } from '../../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../../components/layout/FormPageLayout.tsx'
import { Input } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'
import { FormPage } from '../../components/FormPage.tsx'
import { FormPageUnavailable } from '../../components/FormPageUnavailable.tsx'
import { courseUnavailable } from '../../hooks/useCourseFormAccess.ts'
import { useCourseQuery } from '../../hooks/useCourseQueries.ts'
import { courseCrumb } from '../../utils/routes.ts'
import { useCourseGroupMutations, useCourseGroupsQuery } from '../hooks.ts'
import { groupsRoute } from '../routes.ts'
import type { CourseGroup } from '../types.ts'
import {
  buildCreateGroupRequest,
  buildUpdateGroupRequest,
  draftFromGroup,
  EMPTY_GROUP_DRAFT,
  isGroupDraftDirty,
  MAX_GROUP_ID_NUMBER_LENGTH,
  MAX_GROUP_NAME_LENGTH,
  validateGroupDraft,
} from '../utils.ts'
import type { GroupDraft } from '../utils.ts'

interface GroupFormProps {
  readonly courseId: string
  /** Null creates a new group. */
  readonly group: CourseGroup | null
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function GroupForm({ courseId, group, breadcrumbs }: GroupFormProps) {
  const { t, formatNumber } = useI18n()
  const { create, update } = useCourseGroupMutations(courseId)
  const [initial] = useState<GroupDraft>(() =>
    group === null ? EMPTY_GROUP_DRAFT : draftFromGroup(group),
  )
  const [draft, setDraft] = useState<GroupDraft>(initial)
  const isNew = group === null
  const fallbackPath = groupsRoute(courseId)

  const change = (patch: Partial<GroupDraft>) => setDraft((current) => ({ ...current, ...patch }))

  const submit = async (): Promise<string> => {
    const problems = validateGroupDraft(draft)
    if (Object.keys(problems).length > 0) {
      const fields: Record<string, string> = {}
      if (problems.name === 'required') {
        fields['name'] = t('groups.fieldRequired')
      } else if (problems.name === 'too_long') {
        fields['name'] = t('groups.form.tooLong', { max: formatNumber(MAX_GROUP_NAME_LENGTH) })
      }
      if (problems.id_number === 'too_long') {
        fields['id_number'] = t('groups.form.tooLong', {
          max: formatNumber(MAX_GROUP_ID_NUMBER_LENGTH),
        })
      }
      throw new ApiError(400, 'validation_failed', t('form.checkMarkedFields'), fields)
    }
    if (group === null) {
      await create.mutateAsync(buildCreateGroupRequest(draft))
    } else {
      const body = buildUpdateGroupRequest(draft, initial)
      if (Object.keys(body).length > 0) {
        await update.mutateAsync({ groupId: group.id, body })
      }
    }
    return fallbackPath
  }

  return (
    <FormPage
      title={isNew ? t('groups.form.createTitle') : t('groups.form.editTitle')}
      description={isNew ? t('groups.form.createDesc') : t('groups.form.editDesc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={fallbackPath}
      isDirty={isGroupDraftDirty(draft, initial)}
      submitLabel={isNew ? t('groups.create') : t('common.saveChanges')}
      errorByStatus={{ 403: t('groups.manageForbidden'), 404: t('groups.form.notFoundBody') }}
      errorByCode={{
        group_name_taken: t('groups.form.nameTaken'),
        group_id_number_taken: t('groups.form.idNumberTaken'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <div className="grid gap-4 sm:grid-cols-[1fr_14rem]">
            <Input
              label={t('groups.form.nameLabel')}
              name="name"
              value={draft.name}
              onChange={(event) => change({ name: event.target.value })}
              placeholder={t('groups.form.namePlaceholder')}
              error={errors['name']}
              maxLength={MAX_GROUP_NAME_LENGTH}
              autoComplete="off"
              required
            />
            <Input
              label={t('groups.form.idNumberLabel')}
              name="id_number"
              value={draft.idNumber}
              onChange={(event) => change({ idNumber: event.target.value })}
              hint={t('groups.form.idNumberHint')}
              error={errors['id_number']}
              maxLength={MAX_GROUP_ID_NUMBER_LENGTH}
              mono
              autoComplete="off"
              spellCheck={false}
            />
          </div>
          <RichTextEditor
            label={t('groups.form.descriptionLabel')}
            value={draft.description}
            onChange={(html) => change({ description: html })}
            placeholder={t('groups.form.descriptionPlaceholder')}
            error={errors['description']}
          />
        </>
      )}
    </FormPage>
  )
}

/** Creates a group at /groups/new, or edits one at /groups/:groupId/edit. */
export function GroupFormPage() {
  const { t } = useI18n()
  const { courseId = '', groupId } = useParams()
  const courseQuery = useCourseQuery(courseId)
  const groupsQuery = useCourseGroupsQuery(courseId)
  const isNew = groupId === undefined
  const title = isNew ? t('groups.form.createTitle') : t('groups.form.editTitle')
  const fallbackPath = groupsRoute(courseId)

  // Held once found: a refetch that no longer lists it must not take the open form away.
  const listed = groupsQuery.data?.items.find((candidate) => candidate.id === groupId)
  const [held, setHeld] = useState(listed)
  if (listed !== undefined && held?.id !== listed.id) {
    setHeld(listed)
  }
  const found = held?.id === groupId ? held : undefined

  const course = courseQuery.data
  if (course === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        {...courseUnavailable(t, courseQuery.isError ? courseQuery.error : undefined, () => {
          void courseQuery.refetch()
        })}
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(course),
    { label: t('groups.title'), to: fallbackPath },
    { label: found?.name ?? title },
  ]
  const listing = groupsQuery.data
  const denied = listing !== undefined && !listing.can_manage
  if (listing === undefined || denied) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={fallbackPath}
        error={denied ? new ApiError(403, 'forbidden', '') : groupsQuery.error ?? undefined}
        onRetry={() => void groupsQuery.refetch()}
        loadingLabel={t('groups.loading')}
        forbidden={{ title: t('formPage.forbiddenTitle'), body: t('groups.manageForbidden') }}
      />
    )
  }

  const group = isNew ? null : found
  if (group === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={fallbackPath}
        message={{ title: t('groups.form.notFoundTitle'), body: t('groups.form.notFoundBody') }}
      />
    )
  }

  // Keyed so that the form never carries over between groups.
  return (
    <GroupForm
      key={`${course.id}:${group?.id ?? 'new'}`}
      courseId={course.id}
      group={group}
      breadcrumbs={breadcrumbs}
    />
  )
}
