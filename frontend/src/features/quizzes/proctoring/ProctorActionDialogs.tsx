import { useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import { Button, Dialog, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { toFormError } from '../../courses/utils/format.ts'
import type { ProctorAttemptRow } from './types.ts'

const PRESET_MINUTES = [5, 10, 15, 30] as const

export interface ExtendTimeDialogProps {
  readonly attempt: ProctorAttemptRow
  readonly participantName: string
  readonly pending: boolean
  readonly onConfirm: (minutes: number, reason: string) => Promise<void>
  readonly onClose: () => void
}

export function ExtendTimeDialog({
  participantName,
  pending,
  onConfirm,
  onClose,
}: ExtendTimeDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const [minutesInput, setMinutesInput] = useState('10')
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)

  const handleSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (pending) {
      return
    }
    const parsed = Number.parseInt(minutesInput.trim(), 10)
    if (!Number.isInteger(parsed) || parsed < 1 || parsed > 120) {
      setError(t('quiz.proctor.extendDialog.minutesInvalid'))
      return
    }
    setError(null)
    try {
      await onConfirm(parsed, reason.trim())
      onClose()
    } catch (err: unknown) {
      if (err instanceof ApiError && err.code === 'attempt_closed') {
        setError(t('quiz.proctor.extendDialog.errClosed'))
        return
      }
      if (err instanceof ApiError && err.code === 'attempt_no_deadline') {
        setError(t('quiz.proctor.extendDialog.errNoDeadline'))
        return
      }
      setError(
        toFormError(err, { 403: t('quiz.proctor.forbidden') }, undefined, locale).message,
      )
    }
  }

  return (
    <Dialog
      open
      size="sm"
      title={t('quiz.proctor.extendDialog.title')}
      description={t('quiz.proctor.extendDialog.desc', { name: participantName })}
      preventClose={pending}
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" disabled={pending} onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button
            type="submit"
            form="proctor-extend-form"
            variant="primary"
            loading={pending}
            disabled={pending}
          >
            {pending
              ? t('quiz.proctor.extendDialog.pending')
              : t('quiz.proctor.extendDialog.confirm')}
          </Button>
        </>
      }
    >
      <form id="proctor-extend-form" onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
        <div className="space-y-2">
          <div className="flex flex-wrap gap-1.5">
            {PRESET_MINUTES.map((preset) => (
              <Button
                key={preset}
                type="button"
                size="sm"
                variant={minutesInput === String(preset) ? 'primary' : 'secondary'}
                disabled={pending}
                onClick={() => {
                  setMinutesInput(String(preset))
                  setError(null)
                }}
              >
                {t('quiz.proctor.extendDialog.presetMinutes', {
                  minutes: formatNumber(preset),
                })}
              </Button>
            ))}
          </div>
          <Input
            name="extend_minutes"
            type="number"
            min={1}
            max={120}
            step={1}
            required
            disabled={pending}
            label={t('quiz.proctor.extendDialog.minutesLabel')}
            hint={t('quiz.proctor.extendDialog.minutesHint')}
            value={minutesInput}
            onChange={(event) => {
              setMinutesInput(event.target.value)
              setError(null)
            }}
          />
        </div>

        <Input
          name="reason"
          maxLength={300}
          disabled={pending}
          label={t('quiz.proctor.extendDialog.reasonLabel')}
          placeholder={t('quiz.proctor.extendDialog.reasonPlaceholder')}
          value={reason}
          onChange={(event) => setReason(event.target.value)}
        />

        {error !== null && (
          <p role="alert" className="text-sm text-danger">
            {error}
          </p>
        )}
      </form>
    </Dialog>
  )
}

export interface ForceSubmitDialogProps {
  readonly attempt: ProctorAttemptRow
  readonly participantName: string
  readonly pending: boolean
  readonly onConfirm: (reason: string) => Promise<void>
  readonly onClose: () => void
}

export function ForceSubmitDialog({
  participantName,
  pending,
  onConfirm,
  onClose,
}: ForceSubmitDialogProps) {
  const { t, locale } = useI18n()
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)

  const handleSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (pending) {
      return
    }
    setError(null)
    try {
      await onConfirm(reason.trim())
      onClose()
    } catch (err: unknown) {
      if (err instanceof ApiError && err.code === 'attempt_closed') {
        setError(t('quiz.proctor.forceDialog.errClosed'))
        return
      }
      setError(
        toFormError(err, { 403: t('quiz.proctor.forbidden') }, undefined, locale).message,
      )
    }
  }

  return (
    <Dialog
      open
      size="sm"
      title={t('quiz.proctor.forceDialog.title')}
      description={t('quiz.proctor.forceDialog.desc', { name: participantName })}
      preventClose={pending}
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" disabled={pending} onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button
            type="submit"
            form="proctor-force-form"
            variant="danger"
            loading={pending}
            disabled={pending}
          >
            {pending
              ? t('quiz.proctor.forceDialog.pending')
              : t('quiz.proctor.forceDialog.confirm')}
          </Button>
        </>
      }
    >
      <form id="proctor-force-form" onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
        <Input
          name="reason"
          maxLength={300}
          disabled={pending}
          label={t('quiz.proctor.forceDialog.reasonLabel')}
          placeholder={t('quiz.proctor.forceDialog.reasonPlaceholder')}
          value={reason}
          onChange={(event) => setReason(event.target.value)}
        />

        {error !== null && (
          <p role="alert" className="text-sm text-danger">
            {error}
          </p>
        )}
      </form>
    </Dialog>
  )
}
