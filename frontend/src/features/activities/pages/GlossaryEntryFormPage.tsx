import { useCallback, useState } from 'react'
import { Navigate, useParams } from 'react-router'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { uploadCourseMedia } from '../api.ts'
import {
  draftFromEntry,
  EMPTY_ENTRY_DRAFT,
  MAX_ALIAS_LENGTH,
  MAX_ALIASES,
  MAX_CONCEPT_LENGTH,
  parseEntryDraft,
} from '../glossary/guards.ts'
import type { Glossary, GlossaryEntry, GlossaryEntryDraft } from '../glossary/types.ts'
import {
  useGlossaryEntryMutations,
  useGlossaryEntryQuery,
  useGlossaryQuery,
} from '../glossary/useGlossaryQueries.ts'
import {
  activityRoute,
  editGlossaryEntryRoute,
  invalidField,
  newGlossaryEntryRoute,
} from '../utils/format.ts'

interface EntryFormProps {
  readonly glossary: Glossary
  readonly entry?: GlossaryEntry
  readonly courseMaxUploadBytes?: number
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function EntryForm({ glossary, entry, courseMaxUploadBytes, breadcrumbs }: EntryFormProps) {
  const { t } = useI18n()
  const { activity } = glossary
  const { create, update } = useGlossaryEntryMutations(activity.id)
  const [initial] = useState<GlossaryEntryDraft>(() =>
    entry !== undefined ? draftFromEntry(entry) : EMPTY_ENTRY_DRAFT,
  )
  const [draft, setDraft] = useState(initial)
  const change = (changes: Partial<GlossaryEntryDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(activity.course_id, file)
      return { url: uploaded.url }
    },
    [activity.course_id],
  )

  const submit = async (): Promise<string> => {
    const parsed = parseEntryDraft(draft)
    if (!parsed.ok) {
      const { problem } = parsed
      throw invalidField(
        problem.field,
        problem.kind === 'concept_required'
          ? t('activity.glossary.conceptRequired')
          : problem.kind === 'definition_required'
            ? t('activity.glossary.definitionRequired')
            : problem.kind === 'too_many_aliases'
              ? t('activity.glossary.errTooManyAliases', { max: MAX_ALIASES })
              : t('activity.glossary.errAliasTooLong', { max: MAX_ALIAS_LENGTH }),
      )
    }
    if (entry !== undefined) {
      await update.mutateAsync({ entryId: entry.id, body: parsed.input })
    } else {
      await create.mutateAsync(parsed.input)
    }
    return activityRoute(activity)
  }

  const needsApproval = glossary.require_approval && !glossary.can_manage
  return (
    <FormPage
      title={
        entry !== undefined
          ? t('activity.glossary.formEditTitle')
          : t('activity.glossary.formCreateTitle')
      }
      description={t('activity.glossary.formDesc', { activity: activity.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      isDirty={hasChanges(draft, initial)}
      submitLabel={
        entry !== undefined ? t('common.saveChanges') : t('activity.glossary.addEntry')
      }
      errorByStatus={{
        403: t('activity.glossary.entryForbidden'),
        404: t('activity.glossary.entryNotFoundBody'),
      }}
      errorByCode={{
        glossary_concept_exists: t('activity.glossary.errConceptExists'),
        glossary_entries_by_staff: t('activity.glossary.errStaffOnly'),
        rate_limited: t('activity.glossary.errRateLimited'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          {needsApproval && (
            <p className="max-w-prose text-sm text-text-muted">
              {entry !== undefined && entry.status === 'approved'
                ? t('activity.glossary.formEditApprovalNotice')
                : t('activity.glossary.formApprovalNotice')}
            </p>
          )}
          <Input
            label={t('activity.glossary.conceptLabel')}
            name="concept"
            value={draft.concept}
            onChange={(event) => change({ concept: event.target.value })}
            placeholder={t('activity.glossary.conceptPlaceholder')}
            error={errors['concept']}
            maxLength={MAX_CONCEPT_LENGTH}
            autoComplete="off"
            required
          />
          <RichTextEditor
            label={t('activity.glossary.definitionLabel')}
            value={draft.definitionHtml}
            onChange={(definitionHtml) => change({ definitionHtml })}
            placeholder={t('activity.glossary.definitionPlaceholder')}
            error={errors['definition_html']}
            // Course media uploads require activity:manage on the server.
            onImageUpload={glossary.can_manage ? handleImageUpload : undefined}
            imageMaxBytes={courseMaxUploadBytes}
          />
          <Textarea
            label={t('activity.glossary.aliasesLabel')}
            hint={t('activity.glossary.aliasesHint')}
            name="aliases"
            rows={3}
            value={draft.aliases}
            onChange={(event) => change({ aliases: event.target.value })}
            error={
              errors['aliases'] ??
              Object.entries(errors).find(([field]) => field.startsWith('aliases['))?.[1]
            }
          />
        </>
      )}
    </FormPage>
  )
}

function EntryEditLoader({
  entryId,
  ...props
}: Omit<EntryFormProps, 'entry'> & { readonly entryId: string }) {
  const { t } = useI18n()
  const { activity } = props.glossary
  const query = useGlossaryEntryQuery(activity.id, entryId)
  // Taken once, from a read made now, so that an old cached copy is never saved
  // back. Later refetches leave the open form alone.
  const [loaded, setLoaded] = useState<GlossaryEntry | null>(null)
  if (loaded === null && query.isFetchedAfterMount && !query.isError && query.data !== undefined) {
    setLoaded(query.data)
  }

  if (loaded !== null && loaded.can_edit) {
    return <EntryForm {...props} entry={loaded} />
  }
  return (
    <FormPageUnavailable
      title={t('activity.glossary.formEditTitle')}
      breadcrumbs={props.breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('activity.glossary.entriesLoading')}
      notFound={{
        title: t('activity.glossary.entryNotFoundTitle'),
        body: t('activity.glossary.entryNotFoundBody'),
      }}
      message={
        loaded !== null
          ? {
              title: t('formPage.forbiddenTitle'),
              body: t('activity.glossary.entryForbidden'),
            }
          : undefined
      }
    />
  )
}

/** Dedicated full-page form to write or edit one entry of a glossary. */
export function GlossaryEntryFormPage() {
  const { t } = useI18n()
  const { courseId = '', activityId = '', entryId } = useParams()
  const editing = entryId !== undefined && entryId !== ''
  const title = editing
    ? t('activity.glossary.formEditTitle')
    : t('activity.glossary.formCreateTitle')
  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })

  const query = useGlossaryQuery(activityId)
  const glossary = query.data
  const course = useCourseQuery(glossary?.activity.course_id ?? courseId).data

  if (glossary === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={query.isError ? query.error : undefined}
        onRetry={() => void query.refetch()}
        loadingLabel={t('activity.glossary.loading')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  const { activity } = glossary
  if (activity.course_id !== courseId) {
    return (
      <Navigate
        to={
          editing
            ? editGlossaryEntryRoute(activity.course_id, activity.id, entryId)
            : newGlossaryEntryRoute(activity.course_id, activity.id)
        }
        replace
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    ...(course !== undefined ? [courseCrumb(course)] : []),
    { label: activity.title, to: activityRoute(activity) },
    { label: title },
  ]
  const shared = { glossary, courseMaxUploadBytes: course?.max_upload_bytes, breadcrumbs }

  if (editing) {
    return <EntryEditLoader key={`${activity.id}:${entryId}`} entryId={entryId} {...shared} />
  }
  if (!glossary.can_add_entry) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={activityRoute(activity)}
        width="wide"
        message={{
          title: t('formPage.forbiddenTitle'),
          body: t('activity.glossary.errStaffOnly'),
        }}
      />
    )
  }
  return <EntryForm key={`${activity.id}:new`} {...shared} />
}
