import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { BankNotice } from '../utils/questionBank.ts'

const TONE_CLASSES = {
  success: 'border-success/40 bg-success/10 text-success-foreground',
  warning: 'border-warning bg-warning-soft text-warning-foreground',
} as const

/** The outcome of the last bulk action on the question bank. */
export function QuestionBankNotice({ notice }: { readonly notice: BankNotice }) {
  const { t, formatNumber } = useI18n()
  const tone = notice.type === 'deleted' ? notice.summary.tone : 'success'

  return (
    <div
      role="status"
      className={cn('rounded-sm border px-3.5 py-2 text-sm', TONE_CLASSES[tone])}
    >
      {notice.type === 'moved' ? (
        <p>
          {t('quiz.bank.movedNotice', {
            count: formatNumber(notice.count),
            category: notice.category,
          })}
        </p>
      ) : (
        <>
          <p>
            {t(notice.summary.messageKey, {
              deleted: formatNumber(notice.summary.deleted),
              skipped: formatNumber(notice.summary.skipped),
            })}
          </p>
          {notice.summary.skipped > 0 && (
            <ul className="mt-1 list-disc space-y-0.5 ps-5 text-xs">
              {notice.summary.inUse > 0 && (
                <li>
                  {t('quiz.bank.skippedInUseCount', { count: formatNumber(notice.summary.inUse) })}
                </li>
              )}
              {notice.summary.randomPool > 0 && (
                <li>
                  {t('quiz.bank.skippedRandomPoolCount', {
                    count: formatNumber(notice.summary.randomPool),
                  })}
                </li>
              )}
            </ul>
          )}
        </>
      )}
    </div>
  )
}
