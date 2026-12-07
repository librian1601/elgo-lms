import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { formatCapabilityLabel } from '../../features/iam/utils/formatters.ts'
import { useHasCapability } from '../auth/index.ts'

export interface RequireCapabilityProps {
  readonly capability: string
  readonly children: ReactNode
}

export function RequireCapability({ capability, children }: RequireCapabilityProps) {
  const allowed = useHasCapability(capability)

  if (!allowed) {
    return (
      <section className="mx-auto max-w-lg space-y-5 py-12">
        <div className="space-y-2 border-b border-border pb-5">
          <p className="text-xs font-medium text-accent-foreground">Access denied (403)</p>
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground">
            Access restricted
          </h1>
          <p className="text-sm text-text-muted">
            Your account does not hold the required permission to view this section.
          </p>
        </div>

        <p className="text-sm text-text-muted">
          Required permission:{' '}
          <span className="font-medium text-foreground" title={capability}>
            {formatCapabilityLabel(capability)}
          </span>
        </p>

        <div>
          <Link
            to="/dashboard"
            className="inline-flex h-9 items-center justify-center rounded-sm border border-border bg-surface px-3.5 text-sm font-medium text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            Return to Dashboard
          </Link>
        </div>
      </section>
    )
  }

  return <>{children}</>
}
