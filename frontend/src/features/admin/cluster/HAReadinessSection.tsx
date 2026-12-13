import { StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { summarizeHAChecks } from './clusterLogic.ts'
import type { ClusterCheckStatus, ClusterHACheck, ClusterHACheckKey } from './types.ts'

const STATUS_PRESENTATION: Readonly<
  Record<ClusterCheckStatus, { readonly labelKey: TranslationKey; readonly tone: StatusTone }>
> = {
  pass: { labelKey: 'admin.system.ha.statusPass', tone: 'success' },
  warn: { labelKey: 'admin.system.ha.statusWarn', tone: 'warning' },
  fail: { labelKey: 'admin.system.ha.statusFail', tone: 'danger' },
}

const CHECK_LABEL_KEYS: Readonly<Record<ClusterHACheckKey, TranslationKey>> = {
  storage_driver: 'admin.system.ha.check.storage_driver.label',
  trusted_proxies: 'admin.system.ha.check.trusted_proxies.label',
  redis_pubsub: 'admin.system.ha.check.redis_pubsub.label',
  background_worker: 'admin.system.ha.check.background_worker.label',
  config_source: 'admin.system.ha.check.config_source.label',
}

function localizedCheckDetail(
  check: ClusterHACheck,
  t: ReturnType<typeof useI18n>['t'],
): string {
  switch (check.key) {
    case 'storage_driver':
      return check.status === 'pass'
        ? t('admin.system.ha.check.storage_driver.pass')
        : t('admin.system.ha.check.storage_driver.warn')
    case 'trusted_proxies':
      return check.status === 'pass'
        ? t('admin.system.ha.check.trusted_proxies.pass')
        : t('admin.system.ha.check.trusted_proxies.warn')
    case 'redis_pubsub':
      return check.status === 'pass'
        ? t('admin.system.ha.check.redis_pubsub.pass')
        : t('admin.system.ha.check.redis_pubsub.fail')
    case 'background_worker':
      return check.status === 'pass'
        ? t('admin.system.ha.check.background_worker.pass')
        : check.status === 'warn'
          ? t('admin.system.ha.check.background_worker.warn')
          : t('admin.system.ha.check.background_worker.fail')
    case 'config_source':
      return check.status === 'pass'
        ? t('admin.system.ha.check.config_source.pass')
        : t('admin.system.ha.check.config_source.warn')
  }
}

export interface HAReadinessSectionProps {
  readonly checks: readonly ClusterHACheck[] | undefined
  readonly isPending: boolean
  readonly isError: boolean
}

/** Automated High-Availability Readiness Checklist panel for /admin/system (M6C-05). */
export function HAReadinessSection({
  checks,
  isPending,
  isError,
}: HAReadinessSectionProps) {
  const { t, formatNumber } = useI18n()
  const summary = checks !== undefined ? summarizeHAChecks(checks) : null

  return (
    <section
      aria-labelledby="ha-readiness-heading"
      className="overflow-hidden rounded-md border border-border bg-surface shadow-card"
    >
      <div className="flex flex-col justify-between gap-2 border-b border-border px-5 py-4 sm:flex-row sm:items-center">
        <div className="space-y-0.5">
          <h2 id="ha-readiness-heading" className="text-base font-semibold text-foreground">
            {t('admin.system.ha.title')}
          </h2>
          <p className="text-xs leading-relaxed text-text-muted">
            {t('admin.system.ha.subtitle')}
          </p>
        </div>
        {summary !== null && (
          <p className="font-mono text-xs tabular-nums text-text-muted">
            {t('admin.system.ha.summary', {
              pass: formatNumber(summary.pass),
              warn: formatNumber(summary.warn),
              fail: formatNumber(summary.fail),
            })}
          </p>
        )}
      </div>

      {isError ? (
        <p role="alert" className="px-5 py-4 text-sm text-danger">
          {t('admin.system.cluster.loadError')}
        </p>
      ) : isPending || checks === undefined ? (
        <p aria-live="polite" className="px-5 py-4 text-sm text-text-muted">
          {t('admin.system.checking')}
        </p>
      ) : (
        <ul className="divide-y divide-border">
          {checks.map((check) => {
            const meta = STATUS_PRESENTATION[check.status]
            return (
              <li
                key={check.key}
                className="flex flex-col justify-between gap-3 px-5 py-3.5 sm:flex-row sm:items-start"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2.5">
                    <span className="text-sm font-medium text-foreground">
                      {t(CHECK_LABEL_KEYS[check.key])}
                    </span>
                    {check.value !== undefined && check.value !== '' && (
                      <code className="rounded-sm bg-surface-muted px-1.5 py-0.5 font-mono text-xs text-text-muted">
                        {check.value}
                      </code>
                    )}
                  </div>
                  <p className="text-xs leading-relaxed text-text-muted">
                    {localizedCheckDetail(check, t)}
                  </p>
                </div>
                <div className="shrink-0 sm:pt-0.5">
                  <StatusIndicator
                    label={t(meta.labelKey)}
                    tone={meta.tone}
                    variant="quiet"
                  />
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
