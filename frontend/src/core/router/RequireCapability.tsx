import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { useI18n } from '../i18n/index.ts'
import { formatCapabilityLabel } from '../../features/iam/utils/formatters.ts'
import { useHasAnyCapability, useHasCapability } from '../auth/index.ts'

export interface RequireCapabilityProps {
  readonly capability: string
  readonly children: ReactNode
}

export interface RequireAnyCapabilityProps {
  readonly capabilities: readonly string[]
  readonly children: ReactNode
}

function AccessDeniedView({ capabilityLabel }: { readonly capabilityLabel: string }) {
  const { t } = useI18n()

  return (
    <section className="mx-auto max-w-lg space-y-5 py-12">
      <div className="space-y-2 border-b border-border pb-5">
        <p className="text-xs font-medium text-accent-foreground">{t('auth.accessDeniedCode')}</p>
        <h1 className="font-display text-2xl font-medium tracking-tight text-foreground">
          {t('auth.accessRestrictedTitle')}
        </h1>
        <p className="text-sm text-text-muted">{t('auth.accessRestrictedBody')}</p>
      </div>

      <p className="text-sm text-text-muted">
        {t('auth.requiredPermission')}{' '}
        <span className="font-medium text-foreground">{capabilityLabel}</span>
      </p>

      <div>
        <Link
          to="/dashboard"
          className="inline-flex h-9 items-center justify-center rounded-sm border border-border bg-surface px-3.5 text-sm font-medium text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          {t('auth.returnToDashboard')}
        </Link>
      </div>
    </section>
  )
}

export function RequireCapability({ capability, children }: RequireCapabilityProps) {
  const allowed = useHasCapability(capability)

  if (!allowed) {
    return <AccessDeniedView capabilityLabel={formatCapabilityLabel(capability)} />
  }

  return <>{children}</>
}

export function RequireAnyCapability({ capabilities, children }: RequireAnyCapabilityProps) {
  const allowed = useHasAnyCapability(capabilities)

  if (!allowed) {
    const label = capabilities.map(formatCapabilityLabel).join(' / ')
    return <AccessDeniedView capabilityLabel={label} />
  }

  return <>{children}</>
}
