import { CheckCircle2, ShieldAlert } from 'lucide-react'
import { Button } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { InstallCompleteResponse } from '../types.ts'

export interface InstallDoneViewProps {
  readonly result: InstallCompleteResponse
}

export function InstallDoneView({ result }: InstallDoneViewProps) {
  const { t } = useI18n()

  const handleGoToLogin = (): void => {
    window.location.assign('/login')
  }

  return (
    <section
      aria-labelledby="install-done-title"
      className="rounded-md border border-border bg-surface shadow-card"
    >
      <div className="space-y-2 border-b border-border px-6 py-6 sm:px-8 sm:py-7">
        <div className="flex items-center gap-2.5 text-success">
          <CheckCircle2 className="h-5 w-5 shrink-0" aria-hidden="true" />
          <h1
            id="install-done-title"
            className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl"
          >
            {t('install.done.title')}
          </h1>
        </div>
        <p className="max-w-2xl text-sm leading-relaxed text-text-muted">
          {t('install.done.body')}
        </p>
      </div>

      <div className="space-y-6 px-6 py-6 sm:px-8 sm:py-7">
        <div className="space-y-3">
          <h2 className="text-sm font-medium text-foreground">{t('install.done.account')}</h2>
          <dl className="divide-y divide-border border-y border-border text-sm">
            <div className="grid grid-cols-1 gap-1 py-2.5 sm:grid-cols-3 sm:gap-4">
              <dt className="text-text-muted">{t('install.review.adminEmail')}</dt>
              <dd className="font-medium text-foreground sm:col-span-2">{result.admin.email}</dd>
            </div>
            <div className="grid grid-cols-1 gap-1 py-2.5 sm:grid-cols-3 sm:gap-4">
              <dt className="text-text-muted">{t('install.review.username')}</dt>
              <dd className="font-mono font-medium text-foreground sm:col-span-2">
                {result.admin.username}
              </dd>
            </div>
          </dl>
        </div>

        <div className="flex items-start gap-3 rounded-sm border border-warning bg-warning-soft px-4 py-3 text-xs leading-relaxed text-warning-foreground">
          <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <p>{t('install.done.backupNote')}</p>
        </div>
      </div>

      <div className="flex items-center justify-end border-t border-border bg-surface-muted/40 px-6 py-4 sm:px-8">
        <Button type="button" variant="primary" onClick={handleGoToLogin}>
          {t('install.done.signIn')}
        </Button>
      </div>
    </section>
  )
}
