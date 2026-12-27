import { Paperclip, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { Navigate, useParams } from 'react-router'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Button, Checkbox, Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { uploadCourseMedia } from '../api.ts'
import {
  buildEntryValueMap,
  EMPTY_ENTRY_FIELD_DRAFT,
  initialEntryDrafts,
  parseEntryDraftValues,
} from '../database/guards.ts'
import type { EntryFieldDraft } from '../database/guards.ts'
import type {
  DatabaseDetail,
  DatabaseEntry,
  DatabaseField,
  DatabaseFileValue,
} from '../database/types.ts'
import {
  useDatabaseEntryQuery,
  useDatabaseMutations,
  useDatabaseQuery,
} from '../database/useDatabaseQueries.ts'
import { activityRoute, databaseEntryRoute, formatBytes, invalidField } from '../utils/format.ts'

function LocalImagePreview({ file }: { readonly file: File }) {
  const url = useMemo(() => URL.createObjectURL(file), [file])
  useEffect(() => () => URL.revokeObjectURL(url), [url])

  return (
    <img
      src={url}
      alt={file.name}
      className="max-h-48 max-w-full rounded-sm border border-border object-contain"
    />
  )
}

function FileOrImageFieldInput({
  field,
  draft,
  existingFile,
  maxBytes,
  error,
  onChange,
}: {
  readonly field: DatabaseField
  readonly draft: EntryFieldDraft
  readonly existingFile?: DatabaseFileValue
  readonly maxBytes: number
  readonly error?: string
  readonly onChange: (next: Partial<EntryFieldDraft>) => void
}) {
  const { t, locale } = useI18n()
  const isImage = field.field_type === 'image'
  const inputId = `db-field-${field.id}`

  return (
    <div className="space-y-2">
      <label htmlFor={inputId} className="block text-sm font-medium text-text">
        {field.name}
        {field.required && <span className="ms-1 text-danger">*</span>}
      </label>
      {field.description !== '' && (
        <p className="text-xs text-text-muted">{field.description}</p>
      )}

      {existingFile !== undefined && !draft.removeFile && draft.file === null && (
        <div className="space-y-2 rounded-sm border border-border bg-surface-muted/50 p-3">
          {isImage && (
            <img
              src={existingFile.download_url}
              alt={existingFile.file_name}
              className="max-h-40 max-w-full rounded-sm border border-border object-contain"
            />
          )}
          <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
            <span className="inline-flex items-center gap-1.5 text-text">
              <Paperclip className="h-3.5 w-3.5 text-text-muted" aria-hidden="true" />
              <span>{existingFile.file_name}</span>
              <span className="font-mono text-xs tabular-nums text-text-muted">
                ({formatBytes(existingFile.file_size, locale)})
              </span>
            </span>
            {!field.required && (
              <Button
                type="button"
                variant="ghost-danger"
                size="sm"
                onClick={() => onChange({ removeFile: true, file: null })}
              >
                <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                {t('activity.database.removeFileBtn')}
              </Button>
            )}
          </div>
        </div>
      )}

      {isImage && draft.file !== null && <LocalImagePreview file={draft.file} />}

      <input
        id={inputId}
        type="file"
        accept={isImage ? 'image/png,image/jpeg,image/webp' : undefined}
        onChange={(e) => {
          const picked = e.target.files?.[0] ?? null
          onChange({ file: picked, removeFile: false })
        }}
        className="block w-full text-sm text-text file:me-3 file:rounded-sm file:border file:border-border file:bg-surface-muted file:px-3 file:py-1.5 file:text-sm file:font-medium file:text-text hover:file:bg-border/60"
      />
      <p className="text-xs text-text-muted">
        {isImage
          ? t('activity.database.imageHint', { limit: formatBytes(maxBytes, locale) })
          : t('activity.database.fileHint', { limit: formatBytes(maxBytes, locale) })}
      </p>
      {error !== undefined && (
        <p role="alert" className="text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  )
}

function DatabaseEntryEditor({
  courseId,
  detail,
  existing,
  breadcrumbs,
}: {
  readonly courseId: string
  readonly detail: DatabaseDetail
  readonly existing?: DatabaseEntry
  readonly breadcrumbs: readonly FormPageCrumb[]
}) {
  const { t, locale } = useI18n()
  const { activity, fields, max_upload_bytes: maxUploadBytes, max_image_bytes: maxImageBytes } =
    detail
  const { createEntry, updateEntry } = useDatabaseMutations(activity.id)

  const initial = useMemo(() => initialEntryDrafts(fields, existing), [fields, existing])
  const [drafts, setDrafts] = useState<Record<string, EntryFieldDraft>>(initial)
  const existingMap = useMemo(
    () => (existing !== undefined ? buildEntryValueMap(existing) : new Map()),
    [existing],
  )

  const isDirty = useMemo(() => {
    for (const field of fields) {
      const cur = drafts[field.id] ?? EMPTY_ENTRY_FIELD_DRAFT
      const init = initial[field.id] ?? EMPTY_ENTRY_FIELD_DRAFT
      if (
        cur.text !== init.text ||
        cur.checked !== init.checked ||
        cur.file !== null ||
        cur.removeFile !== init.removeFile ||
        cur.options.length !== init.options.length ||
        cur.options.some((opt, idx) => opt !== init.options[idx])
      ) {
        return true
      }
    }
    return false
  }, [drafts, fields, initial])

  const patchField = (fieldId: string, changes: Partial<EntryFieldDraft>) => {
    setDrafts((prev) => ({
      ...prev,
      [fieldId]: {
        ...(prev[fieldId] ?? EMPTY_ENTRY_FIELD_DRAFT),
        ...changes,
      },
    }))
  }

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(courseId, file)
      return { url: uploaded.url }
    },
    [courseId],
  )

  const handleSubmit = async (): Promise<string> => {
    const parsed = parseEntryDraftValues(fields, drafts, existing, maxUploadBytes, maxImageBytes)
    if (!parsed.ok) {
      const key = `field_${parsed.problem.fieldId}`
      switch (parsed.problem.kind) {
        case 'required':
          throw invalidField(key, t('activity.database.errFieldRequired'))
        case 'invalid_number':
          throw invalidField(key, t('activity.database.errInvalidNumber'))
        case 'invalid_date':
          throw invalidField(key, t('activity.database.errInvalidDate'))
        case 'invalid_url':
          throw invalidField(key, t('activity.database.errInvalidUrl'))
        case 'invalid_option':
          throw invalidField(key, t('activity.database.errInvalidOption'))
        case 'invalid_image_type':
          throw invalidField(key, t('activity.database.errInvalidImageType'))
        case 'file_too_large':
          throw invalidField(
            key,
            t('activity.database.errFileTooLarge', {
              limit: formatBytes(parsed.problem.limit, locale),
            }),
          )
      }
    }

    const saved =
      existing !== undefined
        ? await updateEntry.mutateAsync({
            entryId: existing.id,
            input: { payload: parsed.payload, files: parsed.files },
          })
        : await createEntry.mutateAsync({
            payload: parsed.payload,
            files: parsed.files,
          })

    return databaseEntryRoute(courseId, activity.id, saved.id)
  }

  const title =
    existing !== undefined
      ? t('activity.database.editEntryTitle')
      : t('activity.database.newEntryTitle')

  const fallbackPath =
    existing !== undefined
      ? databaseEntryRoute(courseId, activity.id, existing.id)
      : activityRoute(activity)

  return (
    <FormPage
      title={title}
      description={t('activity.database.entryFormDesc', { activity: activity.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={fallbackPath}
      width="wide"
      isDirty={isDirty}
      submitLabel={
        existing !== undefined
          ? t('common.saveChanges')
          : t('activity.database.submitEntryBtn')
      }
      pendingLabel={t('common.saving')}
      errorByStatus={{ 403: t('activity.database.entryForbidden') }}
      errorByCode={{
        database_student_entries_disabled: t('activity.database.studentEntriesDisabledHint'),
        database_not_open: t('activity.database.errNotOpen'),
        database_closed: t('activity.database.errClosed'),
        database_max_entries_reached: t('activity.database.maxEntriesReachedHint'),
        database_no_fields: t('activity.database.noFieldsStudentHint'),
      }}
      onSubmit={handleSubmit}
    >
      {(errors) => (
        <div className="space-y-6">
          {detail.settings.require_approval && !detail.can_manage && (
            <p className="rounded-sm border border-border bg-surface-muted/60 px-3 py-2 text-xs text-text-muted">
              {existing !== undefined
                ? t('activity.database.reapprovalEditNotice')
                : t('activity.database.approvalNotice')}
            </p>
          )}

          {fields.map((field) => {
            const draft = drafts[field.id] ?? EMPTY_ENTRY_FIELD_DRAFT
            const errKey = `field_${field.id}`
            const fieldError = errors[errKey]
            const existingVal = existingMap.get(field.id)

            switch (field.field_type) {
              case 'text':
                return (
                  <Input
                    key={field.id}
                    label={field.name}
                    name={errKey}
                    value={draft.text}
                    hint={field.description !== '' ? field.description : undefined}
                    error={fieldError}
                    required={field.required}
                    maxLength={2000}
                    onChange={(e) => patchField(field.id, { text: e.target.value })}
                  />
                )
              case 'textarea':
                return (
                  <RichTextEditor
                    key={field.id}
                    label={field.name}
                    hint={field.description !== '' ? field.description : undefined}
                    value={draft.text}
                    error={fieldError}
                    onChange={(html) => patchField(field.id, { text: html })}
                    onImageUpload={handleImageUpload}
                    imageMaxBytes={maxUploadBytes}
                  />
                )
              case 'number':
                return (
                  <Input
                    key={field.id}
                    label={field.name}
                    name={errKey}
                    inputMode="decimal"
                    mono
                    value={draft.text}
                    hint={field.description !== '' ? field.description : undefined}
                    error={fieldError}
                    required={field.required}
                    onChange={(e) => patchField(field.id, { text: e.target.value })}
                  />
                )
              case 'date':
                return (
                  <Input
                    key={field.id}
                    label={field.name}
                    name={errKey}
                    type="date"
                    value={draft.text}
                    hint={field.description !== '' ? field.description : undefined}
                    error={fieldError}
                    required={field.required}
                    onChange={(e) => patchField(field.id, { text: e.target.value })}
                  />
                )
              case 'url':
                return (
                  <Input
                    key={field.id}
                    label={field.name}
                    name={errKey}
                    type="url"
                    inputMode="url"
                    placeholder="https://..."
                    value={draft.text}
                    hint={field.description !== '' ? field.description : undefined}
                    error={fieldError}
                    required={field.required}
                    maxLength={2048}
                    spellCheck={false}
                    onChange={(e) => patchField(field.id, { text: e.target.value })}
                  />
                )
              case 'select':
                return (
                  <Select
                    key={field.id}
                    label={field.name}
                    name={errKey}
                    value={draft.text}
                    hint={field.description !== '' ? field.description : undefined}
                    error={fieldError}
                    required={field.required}
                    options={[
                      { value: '', label: t('activity.database.selectPlaceholder') },
                      ...field.options.map((opt) => ({ value: opt, label: opt })),
                    ]}
                    onChange={(e) => patchField(field.id, { text: e.target.value })}
                  />
                )
              case 'multiselect':
                return (
                  <fieldset key={field.id} className="space-y-2">
                    <legend className="text-sm font-medium text-text">
                      {field.name}
                      {field.required && <span className="ms-1 text-danger">*</span>}
                    </legend>
                    {field.description !== '' && (
                      <p className="text-xs text-text-muted">{field.description}</p>
                    )}
                    <div className="grid gap-2 sm:grid-cols-2">
                      {field.options.map((opt) => {
                        const checked = draft.options.includes(opt)
                        return (
                          <Checkbox
                            key={opt}
                            label={opt}
                            checked={checked}
                            onChange={(e) => {
                              const next = e.target.checked
                                ? [...draft.options, opt]
                                : draft.options.filter((item) => item !== opt)
                              patchField(field.id, { options: next })
                            }}
                          />
                        )
                      })}
                    </div>
                    {fieldError !== undefined && (
                      <p role="alert" className="text-xs text-danger">
                        {fieldError}
                      </p>
                    )}
                  </fieldset>
                )
              case 'checkbox':
                return (
                  <div key={field.id} className="space-y-1">
                    <Checkbox
                      label={field.name}
                      hint={field.description !== '' ? field.description : undefined}
                      checked={draft.checked}
                      onChange={(e) => patchField(field.id, { checked: e.target.checked })}
                    />
                    {fieldError !== undefined && (
                      <p role="alert" className="text-xs text-danger">
                        {fieldError}
                      </p>
                    )}
                  </div>
                )
              case 'file':
                return (
                  <FileOrImageFieldInput
                    key={field.id}
                    field={field}
                    draft={draft}
                    existingFile={existingVal?.file}
                    maxBytes={maxUploadBytes}
                    error={fieldError}
                    onChange={(changes) => patchField(field.id, changes)}
                  />
                )
              case 'image':
                return (
                  <FileOrImageFieldInput
                    key={field.id}
                    field={field}
                    draft={draft}
                    existingFile={existingVal?.file}
                    maxBytes={maxImageBytes}
                    error={fieldError}
                    onChange={(changes) => patchField(field.id, changes)}
                  />
                )
            }
          })}
        </div>
      )}
    </FormPage>
  )
}

export function DatabaseEntryFormPage() {
  const { t } = useI18n()
  const { courseId = '', activityId = '', entryId } = useParams()
  const isEditing = entryId !== undefined && entryId !== ''

  const courseQuery = useCourseQuery(courseId)
  const dbQuery = useDatabaseQuery(activityId)
  const entryQuery = useDatabaseEntryQuery(activityId, entryId ?? '', isEditing)

  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })
  const title = isEditing
    ? t('activity.database.editEntryTitle')
    : t('activity.database.newEntryTitle')

  const loadingError = dbQuery.isError
    ? dbQuery.error
    : isEditing && entryQuery.isError
      ? entryQuery.error
      : undefined

  if (dbQuery.data === undefined || (isEditing && entryQuery.data === undefined)) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={loadingError}
        onRetry={() => {
          void dbQuery.refetch()
          if (isEditing) {
            void entryQuery.refetch()
          }
        }}
        loadingLabel={t('activity.database.loading')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  const detail = dbQuery.data
  if (detail.activity.course_id !== courseId) {
    return <Navigate to={activityRoute(detail.activity)} replace />
  }
  if (!isEditing && !detail.can_add_entry) {
    return <Navigate to={activityRoute(detail.activity)} replace />
  }
  if (isEditing && entryQuery.data !== undefined && !entryQuery.data.entry.can_edit) {
    return <Navigate to={databaseEntryRoute(courseId, activityId, entryQuery.data.entry.id)} replace />
  }

  const breadcrumbs: FormPageCrumb[] = [
    ...(courseQuery.data !== undefined ? [courseCrumb(courseQuery.data)] : []),
    { label: detail.activity.title, to: activityRoute(detail.activity) },
    { label: title },
  ]

  return (
    <DatabaseEntryEditor
      key={isEditing ? entryId : 'new'}
      courseId={courseId}
      detail={detail}
      existing={isEditing ? entryQuery.data?.entry : undefined}
      breadcrumbs={breadcrumbs}
    />
  )
}
