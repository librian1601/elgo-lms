import { useI18n } from '../../../../core/i18n/index.ts'
import type { LockReason } from '../../offline/examSession.ts'

/** A calm notice that answering has stopped, and why. */
export function LockNotice({ reason }: { readonly reason: LockReason }) {
  const { t } = useI18n()
  const copyMap: Readonly<Record<LockReason, { readonly title: string; readonly body: string }>> = {
    time_expired: {
      title: t('exam.lock.timeExpiredTitle'),
      body: t('exam.lock.timeExpiredBody'),
    },
    instructor: {
      title: t('exam.lock.instructorTitle'),
      body: t('exam.lock.instructorBody'),
    },
    submitted: {
      title: t('exam.lock.submittedTitle'),
      body: t('exam.lock.submittedBody'),
    },
    closed: {
      title: t('exam.lock.closedTitle'),
      body: t('exam.lock.closedBody'),
    },
    deleted: {
      title: t('exam.lock.deletedTitle'),
      body: t('exam.lock.deletedBody'),
    },
  }
  const copy = copyMap[reason]

  return (
    <div
      role="status"
      aria-live="polite"
      data-lock-reason={reason}
      className="space-y-1 border-s-2 border-warning bg-surface-muted px-4 py-3"
    >
      <p className="font-display text-lg font-medium text-foreground">{copy.title}</p>
      <p className="max-w-prose text-sm text-text-muted">{copy.body}</p>
    </div>
  )
}
