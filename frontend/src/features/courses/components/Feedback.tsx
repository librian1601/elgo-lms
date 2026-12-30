import { Button } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'

export interface ErrorNoticeProps {
  readonly message: string
  readonly onRetry?: () => void
  readonly onDismiss?: () => void
}

export function ErrorNotice({ message, onRetry, onDismiss }: ErrorNoticeProps) {
  const { t } = useI18n()
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
    >
      <span className="min-w-0 break-words">{message}</span>
      {onRetry !== undefined && (
        <Button size="sm" onClick={onRetry}>
          {t('common.retry')}
        </Button>
      )}
      {onDismiss !== undefined && (
        <Button size="sm" onClick={onDismiss}>
          {t('common.close')}
        </Button>
      )}
    </div>
  )
}
