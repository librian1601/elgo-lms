import { useId, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { Button, Dialog } from '../../../components/ui/index.ts'
import type { DialogSize } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../utils/format.ts'
import type { FormError } from '../utils/format.ts'
import { ErrorNotice } from './Feedback.tsx'

export interface FormDialogProps {
  readonly title: string
  readonly description?: string
  readonly size?: DialogSize
  readonly submitLabel: string
  readonly pendingLabel?: string
  readonly submitDisabled?: boolean
  readonly closeOnBackdrop?: boolean
  readonly errorByStatus?: Readonly<Record<number, string>>
  readonly errorByCode?: Readonly<Record<string, string>>
  readonly onSubmit: () => Promise<void>
  readonly onClose: () => void
  readonly children: (fieldErrors: Readonly<Record<string, string>>) => ReactNode
}

/** A dialog around one form: submit state, server errors, and focus. */
export function FormDialog({
  title,
  description,
  size,
  submitLabel,
  pendingLabel,
  submitDisabled,
  closeOnBackdrop,
  errorByStatus,
  errorByCode,
  onSubmit,
  onClose,
  children,
}: FormDialogProps) {
  const { t, locale } = useI18n()
  const formId = useId()
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<FormError | null>(null)
  const resolvedPendingLabel = pendingLabel ?? t('common.saving')

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setPending(true)
    setError(null)
    try {
      await onSubmit()
      onClose()
    } catch (cause: unknown) {
      setError(toFormError(cause, errorByStatus, errorByCode, locale))
      setPending(false)
      focusFirstInvalid(formId)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={title}
      description={description}
      size={size}
      preventClose={pending}
      closeOnBackdrop={closeOnBackdrop}
      footer={
        <>
          <Button onClick={onClose} disabled={pending}>
            {t('common.cancel')}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            loading={pending}
            disabled={submitDisabled}
          >
            {pending ? resolvedPendingLabel : submitLabel}
          </Button>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={(event) => void submit(event)} className="space-y-4">
        {error !== null && <ErrorNotice message={error.message} />}
        {children(error?.fields ?? NO_FIELD_ERRORS)}
      </form>
    </Dialog>
  )
}
