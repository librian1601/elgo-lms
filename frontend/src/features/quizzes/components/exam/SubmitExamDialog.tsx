import { Flag } from 'lucide-react'
import { useState } from 'react'
import { Button, Dialog } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'
import { ErrorNotice } from '../../../courses/components/Feedback.tsx'
import { toFormError } from '../../../courses/utils/format.ts'
import { SubmitBlockedError } from '../../offline/examSession.ts'

export interface SubmitExamDialogProps {
  readonly total: number
  readonly answered: number
  /** One-based numbers of the questions left empty. */
  readonly unansweredNumbers: readonly number[]
  /** One-based numbers of the questions still marked "ragu-ragu", in exam order. */
  readonly flaggedNumbers: readonly number[]
  readonly unsynced: number
  readonly rejected: number
  readonly online: boolean
  readonly onSubmit: () => Promise<void>
  readonly onClose: () => void
  /** Closes the dialog and shows the first question marked "ragu-ragu". */
  readonly onReviewFlagged: () => void
}

export function SubmitExamDialog({
  total,
  answered,
  unansweredNumbers,
  flaggedNumbers,
  unsynced,
  rejected,
  online,
  onSubmit,
  onClose,
  onReviewFlagged,
}: SubmitExamDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const submit = async () => {
    setPending(true)
    setError(null)
    try {
      await onSubmit()
    } catch (cause: unknown) {
      if (cause instanceof SubmitBlockedError) {
        setError(
          t('exam.submitDialog.blockedOffline', { count: formatNumber(cause.unsynced) }),
        )
      } else {
        setError(
          toFormError(
            cause,
            {
              403: t('exam.submitDialog.err403'),
              404: t('exam.submitDialog.err404'),
            },
            undefined,
            locale,
          ).message,
        )
      }
      setPending(false)
    }
  }

  const empty = total - answered
  const unsure = flaggedNumbers.length > 0
  return (
    <Dialog
      open
      onClose={onClose}
      title={t('exam.submitDialog.title')}
      description={t('exam.submitDialog.desc')}
      size="sm"
      preventClose={pending}
      footer={
        <>
          {unsure ? (
            <Button onClick={onReviewFlagged} disabled={pending}>
              <Flag className="h-4 w-4" aria-hidden="true" />
              <span>{t('exam.submitDialog.reviewFlagged')}</span>
            </Button>
          ) : (
            <Button onClick={onClose} disabled={pending}>
              {t('exam.submitDialog.back')}
            </Button>
          )}
          <Button variant="primary" loading={pending} onClick={() => void submit()}>
            {pending
              ? t('exam.submitDialog.pending')
              : unsure
                ? t('exam.submitDialog.submitAnyway')
                : t('exam.submitFull')}
          </Button>
        </>
      }
    >
      <div className="space-y-4 text-sm text-foreground">
        {error !== null && <ErrorNotice message={error} />}

        {unsure && (
          <p
            role="alert"
            className="flex items-start gap-2.5 rounded-sm border border-warning bg-warning-soft px-3 py-2.5 text-warning-foreground"
          >
            <Flag className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
            <span>
              {t('exam.submitDialog.flaggedWarning', {
                count: formatNumber(flaggedNumbers.length),
                numbers: flaggedNumbers.map((number) => formatNumber(number)).join(', '),
              })}
            </span>
          </p>
        )}

        <dl className="grid grid-cols-2 gap-x-6 gap-y-1 border-y border-border py-3">
          <dt className="text-text-muted">{t('exam.submitDialog.answeredLabel')}</dt>
          <dd className="text-end font-mono tabular-nums">
            {t('exam.submitDialog.answeredRatio', {
              answered: formatNumber(answered),
              total: formatNumber(total),
            })}
          </dd>
          <dt className="text-text-muted">{t('exam.submitDialog.unansweredLabel')}</dt>
          <dd className="text-end font-mono tabular-nums">{formatNumber(empty)}</dd>
        </dl>

        {unansweredNumbers.length > 0 && (
          <p className="text-text-muted">
            {t('exam.submitDialog.emptyPrefix')}{' '}
            <span className="font-mono text-foreground tabular-nums">
              {unansweredNumbers.join(', ')}
            </span>
            {t('exam.submitDialog.emptySuffix')}
          </p>
        )}

        {unsynced > 0 && (
          <p
            role="note"
            className="border-s-2 border-warning bg-warning-soft px-3 py-2 text-warning-foreground"
          >
            {online
              ? t('exam.submitDialog.unsyncedOnline', { count: formatNumber(unsynced) })
              : t('exam.submitDialog.unsyncedOffline', { count: formatNumber(unsynced) })}
          </p>
        )}

        {rejected > 0 && (
          <p
            role="note"
            className="border-s-2 border-danger bg-danger-soft px-3 py-2 text-danger-foreground"
          >
            {t('exam.submitDialog.rejectedWarning', { count: formatNumber(rejected) })}
          </p>
        )}
      </div>
    </Dialog>
  )
}
