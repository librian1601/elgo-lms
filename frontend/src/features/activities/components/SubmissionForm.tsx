import { useEffect, useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Button, FileInput, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import { useSubmitMutation } from '../hooks/useSubmissionQueries.ts'
import type { AssignmentDetail, Submission } from '../types.ts'
import { formatBytes, invalidField } from '../utils/format.ts'

export interface SubmissionFormProps {
  readonly assignment: AssignmentDetail
  /** The work being replaced, if any. */
  readonly previous: Submission | null
  /** Held by the caller: after a refusal the form itself may disappear. */
  readonly error: FormError | null
  readonly onError: (error: FormError | null) => void
  /** The student started changing the work. */
  readonly onEdit: () => void
  readonly onSubmitted: () => void
  readonly onCancel?: () => void
}

export function SubmissionForm({
  assignment,
  previous,
  error,
  onError,
  onEdit,
  onSubmitted,
  onCancel,
}: SubmissionFormProps) {
  const { t, locale } = useI18n()
  const formId = useId()
  const submit = useSubmitMutation(assignment.id)
  const acceptsText = assignment.submission_type !== 'file'
  const acceptsFile = assignment.submission_type !== 'text'
  const initialText = previous?.text_content ?? ''
  const [text, setText] = useState(initialText)
  const [file, setFile] = useState<File | null>(null)
  const fields = error?.fields ?? NO_FIELD_ERRORS

  // Warns before closing the tab on unsent work.
  const dirty = text !== initialText || file !== null
  useEffect(() => {
    if (!dirty) {
      return
    }
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  const oldFile = previous?.file_name
  const dropsFile = oldFile !== undefined && file === null
  const maxFileLabel = formatBytes(assignment.max_file_size_bytes, locale)

  const send = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    onError(null)
    try {
      if (file !== null && file.size > assignment.max_file_size_bytes) {
        throw invalidField('file', t('submission.fileTooLarge', { size: maxFileLabel }))
      }
      await submit.mutateAsync({
        ...(acceptsText && text.trim() !== '' ? { text_content: text } : {}),
        ...(acceptsFile && file !== null ? { file } : {}),
      })
      onSubmitted()
    } catch (cause: unknown) {
      onError(
        toFormError(
          cause,
          { 403: t('submission.errForbidden') },
          {
            submissions_closed: t('submission.errClosed'),
            submission_graded: t('submission.errGraded'),
            validation_failed: t('submission.errValidation'),
          },
          locale,
        ),
      )
      focusFirstInvalid(formId)
    }
  }

  return (
    <form
      id={formId}
      noValidate
      onSubmit={(event) => void send(event)}
      className="max-w-prose space-y-4"
    >
      {error !== null && <ErrorNotice message={error.message} />}

      {oldFile !== undefined && (
        <p className="rounded-sm border border-warning bg-warning-soft px-4 py-3 text-sm wrap-anywhere text-warning-foreground">
          {t('submission.replaceWarningPrefix')}{' '}
          {dropsFile
            ? t('submission.replaceDropsFile', { file: oldFile })
            : t('submission.replaceOverwritesFile', { file: oldFile })}
        </p>
      )}

      {acceptsText ? (
        <Textarea
          label={t('submission.textLabel')}
          name="text_content"
          rows={10}
          value={text}
          onChange={(event) => {
            onEdit()
            setText(event.target.value)
          }}
          error={fields['text_content']}
          maxLength={100000}
        />
      ) : (
        // Keeps an error about text readable when there is no text box.
        fields['text_content'] !== undefined && <ErrorNotice message={fields['text_content']} />
      )}

      {acceptsFile ? (
        <FileInput
          label={t('submission.fileLabel')}
          name="file"
          hint={t('submission.fileHint', { size: maxFileLabel })}
          error={fields['file']}
          onFileChange={(next) => {
            onEdit()
            setFile(next)
          }}
        />
      ) : (
        fields['file'] !== undefined && <ErrorNotice message={fields['file']} />
      )}

      <div className="flex flex-wrap items-center gap-2">
        <Button type="submit" variant="primary" loading={submit.isPending}>
          {submit.isPending
            ? t('submission.sending')
            : previous === null
              ? t('submission.submit')
              : dropsFile && assignment.submission_type !== 'file'
                ? t('submission.resubmitWithoutFile')
                : t('submission.resubmit')}
        </Button>
        {onCancel !== undefined && (
          <Button onClick={onCancel} disabled={submit.isPending}>
            {t('common.cancel')}
          </Button>
        )}
      </div>
    </form>
  )
}
