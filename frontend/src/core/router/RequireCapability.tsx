import type { ReactNode } from 'react'
import { Link } from 'react-router'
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
          <p className="font-mono text-xs uppercase tracking-wider text-text-muted">403 Forbidden</p>
          <h1 className="text-xl font-semibold tracking-tight text-foreground">
            Access restricted
          </h1>
          <p className="text-sm text-text-muted">
            Your account does not hold the required capability to view this section.
          </p>
        </div>

        <p className="text-xs text-text-muted">
          Required capability:{' '}
          <code className="rounded-sm bg-surface-muted px-1.5 py-0.5 font-mono text-foreground">
            {capability}
          </code>
        </p>

        <div>
          <Link
            to="/"
            className="inline-flex h-9 items-center justify-center rounded-sm border border-border bg-surface px-3.5 text-sm font-medium text-foreground transition-colors hover:bg-surface-muted"
          >
            Return to Dashboard
          </Link>
        </div>
      </section>
    )
  }

  return <>{children}</>
}
