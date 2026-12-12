import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import { Checkbox, FileInput, Input, Select, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { QuizSettingsFields } from '../../quizzes/components/QuizSettingsFields.tsx'
import type { SubmissionType } from '../types.ts'
import type { ActivityDraft } from '../utils/draft.ts'
import { getSubmissionTypeLabel } from '../utils/format.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

const SUBMISSION_TYPES: readonly SubmissionType[] = ['both', 'text', 'file']

export interface ActivityFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  /** An existing file cannot be replaced, so editing hides the picker. */
  readonly editing: boolean
}

export function ActivityFields({ draft, onChange, errors, editing }: ActivityFieldsProps) {
  const { t } = useI18n()

  return (
    <>
      {draft.type === 'file' && !editing && (
        <FileInput
          label={t('activity.field.file')}
          name="file"
          hint={t('activity.field.fileHint')}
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

      <Input
        label={t('activity.field.title')}
        name="title"
        value={draft.title}
        onChange={(event) => onChange({ title: event.target.value })}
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

      <Textarea
        label={t('activity.field.summary')}
        name="summary"
        rows={3}
        value={draft.summary}
        onChange={(event) => onChange({ summary: event.target.value })}
        error={errors['summary']}
        maxLength={10000}
      />

      {draft.type === 'page' &&
        (draft.contentFormat === 'html' ? (
          <RichTextEditor
            label={t('activity.field.body')}
            value={draft.body}
            onChange={(body) => onChange({ body })}
            placeholder={t('activity.field.bodyPlaceholder')}
            error={errors['body'] ?? errors['content_format']}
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

      {draft.type === 'assignment' && (
        <AssignmentFields draft={draft} onChange={onChange} errors={errors} />
      )}

      {draft.type === 'quiz' && (
        <QuizSettingsFields
          value={draft.quiz}
          onChange={(changes) => onChange({ quiz: { ...draft.quiz, ...changes } })}
          errors={errors}
        />
      )}

      <Checkbox
        label={t('activity.field.visible')}
        checked={draft.isVisible}
        onChange={(event) => onChange({ isVisible: event.target.checked })}
      />
    </>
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
