import { ChevronDown, ChevronUp, File, X } from 'lucide-react'
import { lazy, Suspense, useCallback, useState } from 'react'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import {
  Button,
  Checkbox,
  FileInput,
  Input,
  RadioGroup,
  Select,
  Textarea,
} from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { QuizSettingsFields } from '../../quizzes/components/QuizSettingsFields.tsx'
import { uploadCourseMedia } from '../api.ts'
import type { ForumType } from '../forum/types.ts'
import type { SubmissionType } from '../types.ts'
import type { ActivityDraft } from '../utils/draft.ts'
import {
  effectiveFolderPerFileLimit,
  MAX_FOLDER_FILES,
  MAX_FOLDER_TOTAL_BYTES,
  MAX_FOLDER_UPLOAD_BATCH,
  validateFolderUploadBatch,
} from '../utils/folderFiles.ts'
import { formatBytes, getSubmissionTypeLabel } from '../utils/format.ts'
import { ChoiceFields } from './ChoiceFields.tsx'
import { FeedbackFields } from './FeedbackFields.tsx'
import { GlossaryFields } from './GlossaryFields.tsx'
import { MultiFileDropzone } from './MultiFileDropzone.tsx'
import { LessonFields } from './LessonFields.tsx'
import { StickyNotesFields } from './StickyNotesFields.tsx'
import { WikiFields } from './WikiFields.tsx'
import { WorkshopFields } from './WorkshopFields.tsx'
import { DatabaseFields } from './DatabaseFields.tsx'
import { ImscpFields } from './ImscpFields.tsx'

const LazyScormFields = lazy(async () => {
  const module = await import('./ScormFields.tsx')
  return { default: module.ScormFields }
})

const LazyH5pFields = lazy(async () => {
  const module = await import('./H5pFields.tsx')
  return { default: module.H5pFields }
})

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

const SUBMISSION_TYPES: readonly SubmissionType[] = ['both', 'text', 'file']

export interface ActivityFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  /** An existing file cannot be replaced, so editing hides the picker. */
  readonly editing: boolean
  /** Enables safe inline image uploads inside rich text editors. */
  readonly courseId?: string
  /** Course-level per-file upload limit from course settings. */
  readonly courseMaxUploadBytes?: number
}

export function ActivityFields({
  draft,
  onChange,
  errors,
  editing,
  courseId,
  courseMaxUploadBytes,
}: ActivityFieldsProps) {
  const { t, locale } = useI18n()

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      if (courseId === undefined) {
        throw new Error('Course context missing')
      }
      const uploaded = await uploadCourseMedia(courseId, file)
      return { url: uploaded.url }
    },
    [courseId],
  )
  const imageUploadHandler = courseId !== undefined ? handleImageUpload : undefined
  const perFileLimit = effectiveFolderPerFileLimit(courseMaxUploadBytes)

  return (
    <>
      {draft.type === 'file' && !editing && (
        <FileInput
          label={t('activity.field.file')}
          name="file"
          hint={
            courseMaxUploadBytes !== undefined
              ? t('submission.fileHint', { size: formatBytes(perFileLimit, locale) })
              : t('activity.field.fileHint')
          }
          error={errors['file']}
          onFileChange={(file) =>
            onChange(
              file !== null && draft.title.trim() === ''
                ? { file, title: file.name.replace(/\.[^.]+$/, '').slice(0, 200) }
                : { file },
            )
          }
        />
      )}
      {draft.type === 'file' && editing && (
        <p className="text-sm text-text-muted">{t('activity.edit.fileImmutable')}</p>
      )}
      {draft.type === 'imscp' && (
        <ImscpFields
          draft={draft}
          onChange={onChange}
          errors={errors}
          editing={editing}
          limitBytes={perFileLimit}
        />
      )}

      <Input
        label={t('activity.field.title')}
        name="title"
        value={draft.title}
        onChange={(event) => onChange({ title: event.target.value })}
        hint={draft.type === 'text_media' ? t('activity.field.textMediaTitleHint') : undefined}
        error={errors['title']}
        maxLength={200}
        autoComplete="off"
        required
      />

      {draft.type === 'url' && (
        <Input
          label={t('activity.field.url')}
          name="external_url"
          type="url"
          inputMode="url"
          value={draft.url}
          onChange={(event) => onChange({ url: event.target.value })}
          placeholder={t('activity.field.urlPlaceholder')}
          error={errors['external_url']}
          maxLength={2048}
          autoComplete="off"
          spellCheck={false}
          required
        />
      )}

      {draft.type !== 'text_media' && draft.type !== 'forum' && (
        <Textarea
          label={t('activity.field.summary')}
          name="summary"
          rows={3}
          value={draft.summary}
          onChange={(event) => onChange({ summary: event.target.value })}
          error={errors['summary']}
          maxLength={10000}
        />
      )}

      {draft.type === 'forum' && (
        <ForumFields
          draft={draft}
          onChange={onChange}
          errors={errors}
          imageUploadHandler={imageUploadHandler}
          courseMaxUploadBytes={courseMaxUploadBytes}
        />
      )}

      {draft.type === 'text_media' && (
        <RichTextEditor
          label={t('activity.field.textMediaBody')}
          value={draft.body}
          onChange={(body) => onChange({ body })}
          placeholder={t('activity.field.textMediaBodyPlaceholder')}
          error={errors['body']}
          onImageUpload={imageUploadHandler}
          imageMaxBytes={courseMaxUploadBytes}
        />
      )}

      {draft.type === 'page' &&
        (draft.contentFormat === 'html' ? (
          <RichTextEditor
            label={t('activity.field.body')}
            value={draft.body}
            onChange={(body) => onChange({ body })}
            placeholder={t('activity.field.bodyPlaceholder')}
            error={errors['body'] ?? errors['content_format']}
            onImageUpload={imageUploadHandler}
            imageMaxBytes={courseMaxUploadBytes}
          />
        ) : (
          // Pages written before the editor stay Markdown: converting them
          // could lose what the editor cannot hold, such as tables and images.
          <Textarea
            label={t('activity.field.bodyMarkdown')}
            hint={t('activity.field.markdownNotice')}
            name="body"
            rows={18}
            value={draft.body}
            onChange={(event) => onChange({ body: event.target.value })}
            error={errors['body'] ?? errors['content_format']}
            maxLength={100000}
          />
        ))}

      {draft.type === 'folder' && !editing && (
        <FolderStagedFilesField
          files={draft.folderFiles}
          perFileLimit={perFileLimit}
          serverError={errors['file']}
          onChange={(folderFiles) => onChange({ folderFiles })}
        />
      )}

      {draft.type === 'assignment' && (
        <AssignmentFields draft={draft} onChange={onChange} errors={errors} />
      )}

      {draft.type === 'quiz' && (
        <QuizSettingsFields
          value={draft.quiz}
          onChange={(changes) => onChange({ quiz: { ...draft.quiz, ...changes } })}
          errors={errors}
          onImageUpload={courseId !== undefined ? handleImageUpload : undefined}
          imageMaxBytes={courseMaxUploadBytes}
        />
      )}

      {draft.type === 'choice' && (
        <ChoiceFields draft={draft} onChange={onChange} errors={errors} />
      )}

      {draft.type === 'feedback' && (
        <FeedbackFields draft={draft} onChange={onChange} errors={errors} editing={editing} />
      )}

      {draft.type === 'glossary' && <GlossaryFields draft={draft} onChange={onChange} />}

      {draft.type === 'sticky_notes' && (
        <StickyNotesFields draft={draft} onChange={onChange} errors={errors} editing={editing} />
      )}

      {draft.type === 'wiki' && (
        <WikiFields draft={draft} onChange={onChange} errors={errors} />
      )}

      {draft.type === 'lesson' && (
        <LessonFields draft={draft} onChange={onChange} errors={errors} editing={editing} />
      )}

      {draft.type === 'workshop' && (
        <WorkshopFields
          draft={draft}
          onChange={onChange}
          errors={errors}
          editing={editing}
          courseId={courseId}
          courseMaxUploadBytes={courseMaxUploadBytes}
        />
      )}

      {draft.type === 'database' && (
        <DatabaseFields draft={draft} onChange={onChange} errors={errors} editing={editing} />
      )}

      {draft.type === 'scorm' && (
        <Suspense
          fallback={
            <p role="status" className="text-sm text-text-muted">
              {t('activity.scorm.loadingForm')}
            </p>
          }
        >
          <LazyScormFields
            draft={draft}
            onChange={onChange}
            errors={errors}
            editing={editing}
            limitBytes={perFileLimit}
          />
        </Suspense>
      )}

      {draft.type === 'h5p' && (
        <Suspense
          fallback={
            <p role="status" className="text-sm text-text-muted">
              {t('activity.h5p.loadingForm')}
            </p>
          }
        >
          <LazyH5pFields
            draft={draft}
            onChange={onChange}
            errors={errors}
            editing={editing}
            limitBytes={perFileLimit}
          />
        </Suspense>
      )}

      <Checkbox
        label={t('activity.field.visible')}
        checked={draft.isVisible}
        onChange={(event) => onChange({ isVisible: event.target.checked })}
      />
    </>
  )
}

interface FolderStagedFilesFieldProps {
  readonly files: readonly File[]
  readonly perFileLimit: number
  readonly serverError?: string
  readonly onChange: (files: readonly File[]) => void
}

function FolderStagedFilesField({
  files,
  perFileLimit,
  serverError,
  onChange,
}: FolderStagedFilesFieldProps) {
  const { t, locale } = useI18n()
  const [localError, setLocalError] = useState<string | undefined>(undefined)

  const handleAdd = (incoming: readonly File[]) => {
    const existingBytes = files.reduce((sum, item) => sum + item.size, 0)
    const problem = validateFolderUploadBatch(incoming, {
      existingCount: files.length,
      existingBytes,
      perFileLimitBytes: perFileLimit,
    })
    if (problem !== null) {
      switch (problem.kind) {
        case 'batch_limit':
          setLocalError(t('activity.folder.errBatchLimit', { max: problem.max }))
          return
        case 'max_files':
          setLocalError(t('activity.folder.errMaxFiles', { max: problem.max }))
          return
        case 'empty_file':
          setLocalError(t('activity.folder.errEmptyFile', { name: problem.name }))
          return
        case 'too_large':
          setLocalError(
            t('activity.folder.errTooLarge', {
              name: problem.name,
              limit: formatBytes(problem.limit, locale),
            }),
          )
          return
        case 'max_total':
          setLocalError(
            t('activity.folder.errMaxTotal', {
              limit: formatBytes(problem.limit, locale),
            }),
          )
          return
      }
    }
    setLocalError(undefined)
    onChange([...files, ...incoming])
  }

  const move = (index: number, offset: -1 | 1) => {
    const next = [...files]
    const current = next[index]
    const target = next[index + offset]
    if (current === undefined || target === undefined) {
      return
    }
    next[index] = target
    next[index + offset] = current
    onChange(next)
  }

  const remove = (index: number) => {
    onChange(files.filter((_, i) => i !== index))
    setLocalError(undefined)
  }

  return (
    <div className="space-y-3">
      <MultiFileDropzone
        label={t('activity.field.folderFiles')}
        prompt={t('activity.folder.dropPrompt')}
        chooseLabel={t('activity.folder.chooseFiles')}
        hint={`${t('activity.field.folderFilesHint')} ${t('activity.folder.limitHint', {
          perFile: formatBytes(perFileLimit, locale),
          maxBatch: MAX_FOLDER_UPLOAD_BATCH,
          maxFiles: MAX_FOLDER_FILES,
          maxTotal: formatBytes(MAX_FOLDER_TOTAL_BYTES, locale),
        })}`}
        error={localError ?? serverError}
        onFiles={handleAdd}
      />

      {files.length > 0 && (
        <div className="space-y-2 border-t border-border pt-3">
          <p className="text-xs font-medium text-text-muted">
            {t('activity.folder.stagedHeading', { count: files.length })}
          </p>
          <ul className="divide-y divide-border">
            {files.map((file, index) => (
              <li
                key={`${file.name}:${file.size}:${index}`}
                className="flex items-center gap-3 py-2 text-sm"
              >
                <span
                  aria-hidden="true"
                  className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-sm bg-surface-muted text-text-muted"
                >
                  <File className="h-3.5 w-3.5" />
                </span>
                <div className="min-w-0 flex-1">
                  <p translate="no" className="truncate font-medium text-foreground">
                    {file.name}
                  </p>
                  <p className="font-mono text-xs tabular-nums text-text-muted">
                    {formatBytes(file.size, locale)}
                  </p>
                </div>
                <div className="flex items-center">
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={index === 0}
                    aria-label={t('activity.folder.moveUp', { name: file.name })}
                    onClick={() => move(index, -1)}
                  >
                    <ChevronUp className="h-4 w-4" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={index === files.length - 1}
                    aria-label={t('activity.folder.moveDown', { name: file.name })}
                    onClick={() => move(index, 1)}
                  >
                    <ChevronDown className="h-4 w-4" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    aria-label={t('activity.folder.removeStaged', { name: file.name })}
                    onClick={() => remove(index)}
                  >
                    <X className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}

function AssignmentFields({ draft, onChange, errors }: Omit<ActivityFieldsProps, 'editing'>) {
  const { t, locale } = useI18n()
  const acceptsFile = draft.submissionType !== 'text'
  const submissionTypeOptions = SUBMISSION_TYPES.map((value) => ({
    value,
    label: getSubmissionTypeLabel(value, locale),
  }))

  return (
    <>
      <Textarea
        label={t('activity.field.instructions')}
        name="instructions"
        rows={14}
        value={draft.instructions}
        onChange={(event) => onChange({ instructions: event.target.value })}
        error={errors['instructions']}
        maxLength={100000}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <Select
          label={t('activity.field.submissionType')}
          name="submission_type"
          value={draft.submissionType}
          options={submissionTypeOptions}
          onChange={(event) => {
            const value = event.target.value
            onChange({ submissionType: value === 'text' || value === 'file' ? value : 'both' })
          }}
          error={errors['submission_type']}
        />
        <Input
          label={t('activity.field.maxScore')}
          name="max_score"
          inputMode="decimal"
          mono
          value={draft.maxScore}
          onChange={(event) => onChange({ maxScore: event.target.value })}
          error={errors['max_score']}
          autoComplete="off"
          required
        />
        <Input
          label={t('activity.field.dueAt')}
          name="due_at"
          type="datetime-local"
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          value={draft.dueAt}
          onChange={(event) => onChange({ dueAt: event.target.value })}
          error={errors['due_at']}
        />
        {draft.allowLate && (
          <Input
            label={t('activity.field.lateCutoff')}
            name="late_cutoff_at"
            type="datetime-local"
            hint={t('activity.field.lateCutoffHint')}
            value={draft.lateCutoffAt}
            onChange={(event) => onChange({ lateCutoffAt: event.target.value })}
            error={errors['late_cutoff_at']}
          />
        )}
        {acceptsFile && (
          <Input
            label={t('activity.field.maxFileMb')}
            name="max_file_size_bytes"
            inputMode="decimal"
            mono
            hint={t('activity.field.maxFileMbHint')}
            value={draft.maxFileMb}
            onChange={(event) => onChange({ maxFileMb: event.target.value })}
            error={errors['max_file_size_bytes']}
            autoComplete="off"
          />
        )}
      </div>
      <Checkbox
        label={t('activity.field.allowLate')}
        hint={t('activity.field.allowLateHint')}
        checked={draft.allowLate}
        onChange={(event) => onChange({ allowLate: event.target.checked })}
      />
    </>
  )
}

interface ForumFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly imageUploadHandler?: (file: File) => Promise<{ readonly url: string }>
  readonly courseMaxUploadBytes?: number
}

function ForumFields({
  draft,
  onChange,
  errors,
  imageUploadHandler,
  courseMaxUploadBytes,
}: ForumFieldsProps) {
  const { t } = useI18n()
  const forumTypeOptions: readonly RadioOption<ForumType>[] = [
    {
      value: 'general',
      label: t('activity.forum.typeGeneral'),
      hint: t('activity.forum.typeGeneralHint'),
    },
    {
      value: 'announcements',
      label: t('activity.forum.typeAnnouncements'),
      hint: t('activity.forum.typeAnnouncementsHint'),
    },
  ]

  return (
    <>
      <div className="space-y-1.5">
        <RadioGroup
          legend={t('activity.forum.fieldTypeLegend')}
          name="forum_type"
          value={draft.forumType}
          options={forumTypeOptions}
          onChange={(forumType) => onChange({ forumType })}
        />
        {errors['forum_type'] !== undefined && (
          <p role="alert" className="text-xs text-danger">
            {errors['forum_type']}
          </p>
        )}
      </div>

      {draft.forumType === 'general' ? (
        <Checkbox
          label={t('activity.forum.fieldAllowStudentThreads')}
          hint={t('activity.forum.fieldAllowStudentThreadsHint')}
          checked={draft.allowStudentThreads}
          onChange={(event) => onChange({ allowStudentThreads: event.target.checked })}
        />
      ) : (
        <p className="rounded-sm border border-border bg-surface-muted/60 px-3 py-2 text-xs text-text-muted">
          {t('activity.forum.announcementsOnlyHint')}
        </p>
      )}

      <RichTextEditor
        label={t('activity.forum.fieldDescription')}
        value={draft.summary}
        onChange={(summary) => onChange({ summary })}
        placeholder={t('activity.forum.fieldDescriptionPlaceholder')}
        error={errors['summary']}
        onImageUpload={imageUploadHandler}
        imageMaxBytes={courseMaxUploadBytes}
      />
    </>
  )
}
