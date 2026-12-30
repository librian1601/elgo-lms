import { useHealthQuery } from '../../../api/client.ts'
import { SourceAttribution } from '../../../components/layout/SourceAttribution.tsx'
import { StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import { LegalLinks } from '../../legal/components/LegalLinks.tsx'

/** The footer of the home page, whichever layout it has. */
export function PortalFooter() {
  const { theme } = useTheme()
  const { t } = useI18n()
  const healthQuery = useHealthQuery()
  const health = healthQuery.data
  const institutionName = theme.institution_name.trim() || 'elgo-lms'

  return (
    <footer className="mt-auto border-t border-border bg-surface">
      <div className="mx-auto flex max-w-6xl flex-col justify-between gap-4 px-5 py-6 text-xs text-text-muted sm:flex-row sm:items-center sm:px-8">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span translate="no" className="font-display text-sm font-semibold text-foreground">
            {institutionName}
          </span>
          <span className="text-border" aria-hidden="true">
            |
          </span>
          <span>{theme.institution_tagline?.trim() || t('home.footerTagline')}</span>
        </div>

        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <div aria-live="polite" className="flex items-center gap-2">
            <span>{t('home.serviceStatus')}</span>
            {healthQuery.isPending ? (
              <StatusIndicator label={t('home.statusChecking')} tone="neutral" variant="quiet" />
            ) : healthQuery.isError ? (
              <StatusIndicator
                label={t('home.statusUnavailable')}
                tone="warning"
                variant="quiet"
              />
            ) : health !== undefined ? (
              <StatusIndicator
                label={
                  health.status === 'ok' ? t('home.statusOperational') : t('home.statusDegraded')
                }
                tone={health.status === 'ok' ? 'success' : 'warning'}
                variant={health.status === 'ok' ? 'quiet' : 'badge'}
              />
            ) : null}
          </div>

          <span className="hidden text-border sm:inline" aria-hidden="true">
            |
          </span>

          <LegalLinks />

          <span className="hidden text-border sm:inline" aria-hidden="true">
            |
          </span>

          <SourceAttribution />
        </div>
      </div>
    </footer>
  )
}
