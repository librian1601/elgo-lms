import { AlertTriangle } from 'lucide-react'
import { StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { checkStatusLabel, checkStatusTone, translateCheckCode } from '../draft.ts'
import type { ConnectionComponent } from '../draft.ts'
import type {
  InstallCheck,
  InstallConnectionsReport,
  InstallStorageDriver,
} from '../types.ts'

export interface ConnectionReportProps {
  readonly report: InstallConnectionsReport
  readonly storageDriver?: InstallStorageDriver
}

interface ReportRow {
  readonly component: ConnectionComponent
  readonly title: string
  readonly check: InstallCheck
  readonly serverVersion?: string
}

export function ConnectionReport({ report, storageDriver }: ConnectionReportProps) {
  const { t } = useI18n()

  const rows: readonly ReportRow[] = [
    {
      component: 'database',
      title: t('install.db.title'),
      check: report.database,
      serverVersion: report.database.server_version,
    },
    {
      component: 'redis',
      title: t('install.redis.title'),
      check: report.redis,
    },
    {
      component: 'storage',
      title: t('install.storage.title'),
      check: report.storage,
    },
  ]

  return (
    <div aria-live="polite" className="space-y-4">
      <h3 className="text-sm font-medium text-foreground">
        {t('install.connections.resultsTitle')}
      </h3>

      {report.database.already_installed && (
        <div
          role="alert"
          className="flex items-start gap-3 rounded-sm border border-warning bg-warning-soft px-4 py-3 text-sm text-warning-foreground"
        >
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <div className="space-y-1">
            <p className="font-medium">{t('install.connections.alreadyInstalledTitle')}</p>
            <p className="text-xs leading-relaxed">
              {t('install.connections.alreadyInstalledBody')}
            </p>
          </div>
        </div>
      )}

      <ul className="divide-y divide-border border-y border-border">
        {rows.map((row) => {
          const summary = translateCheckCode(
            row.component,
            row.check.code,
            t,
            row.component === 'storage' ? storageDriver : undefined,
          )
          const showServerMessage =
            row.check.status !== 'ok' &&
            row.check.code !== 'already_installed' &&
            row.check.message.trim().length > 0

          return (
            <li key={row.component} className="flex flex-col gap-1 py-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-sm font-medium text-foreground">{row.title}</span>
                <StatusIndicator
                  tone={checkStatusTone(row.check.status)}
                  variant={row.check.status === 'ok' ? 'quiet' : 'badge'}
                  label={checkStatusLabel(row.check.status, t)}
                />
              </div>

              <p className="text-xs leading-relaxed text-text-muted">{summary}</p>

              {row.serverVersion !== undefined && row.serverVersion.trim().length > 0 && (
                <p className="font-mono text-xs text-text-muted tabular-nums">
                  {t('install.connections.serverVersion', { version: row.serverVersion })}
                </p>
              )}

              {showServerMessage && (
                <p className="text-xs text-text-muted">
                  {t('install.check.serverSays', { message: row.check.message })}
                </p>
              )}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
