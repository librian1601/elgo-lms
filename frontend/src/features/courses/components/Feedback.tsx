import { Button } from '../../../components/ui/index.ts'

export interface ErrorNoticeProps {
  readonly message: string
  readonly onRetry?: () => void
}

export function ErrorNotice({ message, onRetry }: ErrorNoticeProps) {
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
    >
      <span className="min-w-0 break-words">{message}</span>
      {onRetry !== undefined && (
        <Button size="sm" onClick={onRetry}>
          Coba lagi
        </Button>
      )}
    </div>
  )
}
