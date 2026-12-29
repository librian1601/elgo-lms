import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Button, Dialog, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { focusFirstInvalid, toFormError } from '../../courses/utils/format.ts'
import type { Certificate } from '../types.ts'
import { MAX_REVOKE_REASON_LENGTH } from '../utils/certificateTemplate.ts'

export interface RevokeCertificateDialogProps {
  readonly certificate: Certificate
  readonly onRevoke: (reason: string) => Promise<void>
  readonly onClose: () => void
}

/** Mounted only while open, so a reason never carries over to another certificate. */
export function RevokeCertificateDialog({
  certificate,
  onRevoke,
  onClose,
}: RevokeCertificateDialogProps) {
  const { t, locale } = useI18n()
  const formId = useId()
  const [reason, setReason] = useState('')
  const [reasonError, setReasonError] = useState<string | undefined>(undefined)
  const [failure, setFailure] = useState<string | null>(null)
  const [pending, setPending] = useState(false)

  const submit = async (event: FormEvent): Promise<void> => {
    event.preventDefault()
    const trimmed = reason.trim()
    if (trimmed === '' || Array.from(trimmed).length > MAX_REVOKE_REASON_LENGTH) {
      setReasonError(
        t(trimmed === '' ? 'certificates.revoke.reasonRequired' : 'certificates.revoke.reasonTooLong'),
      )
      focusFirstInvalid(formId)
      return
    }
    setPending(true)
    setFailure(null)
    try {
      await onRevoke(trimmed)
      onClose()
    } catch (cause: unknown) {
      const error = toFormError(
        cause,
        {},
        { certificate_already_revoked: t('certificates.error.alreadyRevoked') },
        locale,
      )
      setReasonError(error.fields['reason'])
      setFailure(error.message)
      setPending(false)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('certificates.revoke.title')}
      preventClose={pending}
      closeOnBackdrop={false}
      footer={
        <>
          <Button onClick={onClose} disabled={pending}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="danger" loading={pending}>
            {pending ? t('certificates.revoke.pending') : t('certificates.revoke.confirm')}
          </Button>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={(event) => void submit(event)} className="space-y-4">
        {failure !== null && <ErrorNotice message={failure} />}
        <p className="text-sm break-words text-foreground">
          {t('certificates.revoke.body', {
            name: certificate.recipient_name,
            code: certificate.code,
          })}
        </p>
        <Textarea
          label={t('certificates.revoke.reasonLabel')}
          hint={t('certificates.revoke.reasonHint')}
          error={reasonError}
          value={reason}
          required
          onChange={(event) => {
            setReason(event.target.value)
            setReasonError(undefined)
          }}
        />
      </form>
    </Dialog>
  )
}
