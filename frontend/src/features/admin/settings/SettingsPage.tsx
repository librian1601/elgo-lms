import type { ReactNode } from 'react'
import { Button } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'

export interface SettingsPageProps {
  readonly title: string
  readonly description: string
  readonly children: ReactNode
}

export function SettingsPage({ title, description, children }: SettingsPageProps) {
  return (
    <div className="space-y-6">
      <header className="space-y-1 border-b border-border pb-5">
        <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
          {title}
        </h1>
        <p className="max-w-2xl text-sm text-text-muted">{description}</p>
      </header>
      {children}
    </div>
  )
}

export interface SettingsPendingProps {
  readonly isError: boolean
  readonly isFetching: boolean
  readonly loadingText: string
  readonly errorText: string
  readonly onRetry: () => void
}

/** Shown in place of the form until the settings are there. */
export function SettingsPending({
  isError,
  isFetching,
  loadingText,
  errorText,
  onRetry,
}: SettingsPendingProps) {
  const { t } = useI18n()
  if (!isError) {
    return (
      <p role="status" className="py-8 text-sm text-text-muted">
        {loadingText}
      </p>
    )
  }
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
    >
      <span>{errorText}</span>
      <Button variant="secondary" size="sm" loading={isFetching} onClick={onRetry}>
        {t('common.retry')}
      </Button>
    </div>
  )
}

export type SettingsNoticeState =
  | { readonly tone: 'success' }
  | { readonly tone: 'danger'; readonly message: string }

/** The outcome of the last save. The success text is translated as it renders. */
export function SettingsNotice({
  notice,
  savedText,
}: {
  readonly notice: SettingsNoticeState | null
  readonly savedText: string
}) {
  if (notice === null) {
    return null
  }
  return notice.tone === 'success' ? (
    <div
      role="status"
      className="rounded-sm border border-success bg-success-soft px-4 py-3 text-sm text-success-foreground"
    >
      {savedText}
    </div>
  ) : (
    <div
      role="alert"
      data-form-error
      className="rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
    >
      {notice.message}
    </div>
  )
}
