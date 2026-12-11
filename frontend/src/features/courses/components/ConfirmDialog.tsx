import { useState } from 'react'
import type { ReactNode } from 'react'
import { Button, Dialog } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { toFormError } from '../utils/format.ts'
import { ErrorNotice } from './Feedback.tsx'

export interface ConfirmDialogProps {
  readonly title: string
  readonly confirmLabel: string
  readonly pendingLabel: string
  readonly tone?: 'primary' | 'danger'
  /** Messages for statuses whose meaning this action knows. */
  readonly errorByStatus?: Readonly<Record<number, string>>
  readonly errorByCode?: Readonly<Record<string, string>>
  readonly onConfirm: () => Promise<void>
  readonly onClose: () => void
  readonly children: ReactNode
}

/** Mounted only while a confirmation is open, so its error never outlives it. */
export function ConfirmDialog({
  title,
  confirmLabel,
  pendingLabel,
  tone = 'danger',
  errorByStatus,
  errorByCode,
  onConfirm,
  onClose,
  children,
}: ConfirmDialogProps) {
  const { t, locale } = useI18n()
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const confirm = async () => {
    setPending(true)
    setError(null)
    try {
      await onConfirm()
      onClose()
    } catch (cause: unknown) {
      setError(toFormError(cause, errorByStatus, errorByCode, locale).message)
      setPending(false)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={title}
      size="sm"
      preventClose={pending}
      footer={
        <>
          <Button onClick={onClose} disabled={pending}>
            {t('common.cancel')}
          </Button>
          <Button variant={tone} loading={pending} onClick={() => void confirm()}>
            {pending ? pendingLabel : confirmLabel}
          </Button>
        </>
      }
    >
      <div className="space-y-4 text-sm break-words text-foreground">
        {error !== null && <ErrorNotice message={error} />}
        {children}
      </div>
    </Dialog>
  )
}
