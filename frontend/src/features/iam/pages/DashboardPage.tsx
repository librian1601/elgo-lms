import { useMemo } from 'react'
import { Link } from 'react-router'
import { useHealthQuery } from '../../../api/client.ts'
import { Button, StatusIndicator } from '../../../components/ui/index.ts'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import {
  formatUtcDate,
  formatUtcTimestamp,
  groupCapabilitiesByDomain,
} from '../utils/formatters.ts'

export function DashboardPage() {
  const user = useAuthStore((state) => state.user)
  const canReadUsers = useHasCapability('user:read')
  const { mode } = useTheme()
  const healthQuery = useHealthQuery()

  const capabilityGroups = useMemo(
    () => groupCapabilitiesByDomain(user?.capabilities ?? []),
    [user?.capabilities],
  )

  const extensionContext = useMemo(
    () => ({
      page: 'dashboard',
      themeMode: mode,
      userId: user?.id ?? null,
      healthStatus: healthQuery.data?.status ?? null,
    }),
    [healthQuery.data?.status, mode, user?.id],
  )

  if (user === null) {
    return null
  }

  const health = healthQuery.data

  return (
    <div className="space-y-10">
      <header className="flex flex-col justify-between gap-4 border-b border-border pb-6 sm:flex-row sm:items-end">
        <div className="space-y-1.5">
          <p className="text-xs font-medium uppercase tracking-wider text-text-muted">Workspace</p>
          <h1 className="text-2xl font-semibold tracking-tight text-foreground">
            {user.full_name}
          </h1>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-text-muted">
            <span className="font-mono text-xs">@{user.username}</span>
            <span aria-hidden="true">·</span>
            <span>{user.email}</span>
            <span aria-hidden="true">·</span>
            <StatusIndicator
              label={user.is_active ? 'Active' : 'Inactive'}
              tone={user.is_active ? 'success' : 'neutral'}
              variant="quiet"
            />
          </div>
        </div>

        {canReadUsers && (
          <Link
            to="/admin/users"
            className="inline-flex h-9 items-center justify-center rounded-sm border border-border bg-surface px-3.5 text-sm font-medium text-foreground transition-colors hover:bg-surface-muted"
          >
            Manage users
          </Link>
        )}
      </header>

      <section className="grid grid-cols-1 gap-10 lg:grid-cols-12">
        <div className="space-y-4 lg:col-span-5">
          <div className="flex items-baseline justify-between border-b border-border pb-2">
            <h2 className="text-xs font-semibold uppercase tracking-wider text-text-muted">
              Assigned roles
            </h2>
            <span className="font-mono text-xs tabular-nums text-text-muted">
              {user.roles.length}
            </span>
          </div>

          {user.roles.length === 0 ? (
            <p className="text-sm text-text-muted">No roles are currently assigned to this account.</p>
          ) : (
            <ul className="divide-y divide-border">
              {user.roles.map((assignment) => (
                <li key={assignment.id} className="flex items-start justify-between gap-4 py-3">
                  <div className="min-w-0">
                    <p className="text-sm font-medium text-foreground">{assignment.role_name}</p>
                    <p className="font-mono text-xs text-text-muted">{assignment.role_slug}</p>
                  </div>
                  <div className="shrink-0 text-right font-mono text-xs tabular-nums text-text-muted">
                    <p>{assignment.context_type}</p>
                    {assignment.context_id !== undefined && (
                      <p className="max-w-36 truncate" title={assignment.context_id}>
                        {assignment.context_id}
                      </p>
                    )}
                    <p className="text-text-muted">{formatUtcDate(assignment.created_at)}</p>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="space-y-4 lg:col-span-7">
          <div className="flex items-baseline justify-between border-b border-border pb-2">
            <h2 className="text-xs font-semibold uppercase tracking-wider text-text-muted">
              System capabilities
            </h2>
            <span className="font-mono text-xs tabular-nums text-text-muted">
              {user.capabilities.length} granted
            </span>
          </div>

          {capabilityGroups.length === 0 ? (
            <p className="text-sm text-text-muted">
              No system-context capabilities are granted to this account.
            </p>
          ) : (
            <dl className="divide-y divide-border">
              {capabilityGroups.map((group) => (
                <div
                  key={group.domain}
                  className="grid grid-cols-1 gap-1.5 py-2.5 sm:grid-cols-12 sm:gap-4"
                >
                  <dt className="text-xs font-medium uppercase tracking-wide text-text-muted sm:col-span-3">
                    {group.domain}
                  </dt>
                  <dd className="flex flex-wrap gap-x-4 gap-y-1 font-mono text-xs text-foreground sm:col-span-9">
                    {group.capabilities.map((cap) => (
                      <span key={cap}>{cap}</span>
                    ))}
                  </dd>
                </div>
              ))}
            </dl>
          )}
        </div>
      </section>

      <ExtensionSlot
        name="app.dashboard.widgets"
        context={extensionContext}
        className="grid grid-cols-1 gap-6 border-t border-border pt-6 md:grid-cols-2"
      />

      <footer
        aria-live="polite"
        className="border-t border-border pt-5 text-xs text-text-muted"
      >
        <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <span className="font-medium uppercase tracking-wider text-text-muted">System</span>

            {healthQuery.isPending ? (
              <StatusIndicator label="Checking health…" tone="neutral" variant="quiet" />
            ) : healthQuery.isError ? (
              <StatusIndicator label="API unreachable" tone="danger" variant="badge" />
            ) : health !== undefined ? (
              <>
                <StatusIndicator
                  label={health.status === 'ok' ? 'Operational' : 'Degraded'}
                  tone={health.status === 'ok' ? 'success' : 'warning'}
                  variant={health.status === 'ok' ? 'quiet' : 'badge'}
                />
                <span aria-hidden="true" className="text-border">
                  |
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span>PostgreSQL</span>
                  <StatusIndicator
                    label={health.database}
                    tone={health.database === 'up' ? 'success' : 'danger'}
                    variant={health.database === 'up' ? 'quiet' : 'badge'}
                  />
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span>Redis</span>
                  <StatusIndicator
                    label={health.redis}
                    tone={health.redis === 'up' ? 'success' : 'danger'}
                    variant={health.redis === 'up' ? 'quiet' : 'badge'}
                  />
                </span>
              </>
            ) : null}
          </div>

          <div className="flex items-center gap-3">
            {health !== undefined && (
              <time dateTime={health.timestamp} className="font-mono tabular-nums text-text-muted">
                {formatUtcTimestamp(health.timestamp)}
              </time>
            )}
            <Button
              variant="ghost"
              size="sm"
              disabled={healthQuery.isFetching}
              onClick={() => {
                void healthQuery.refetch()
              }}
            >
              {healthQuery.isFetching ? 'Checking…' : 'Refresh'}
            </Button>
          </div>
        </div>
      </footer>
    </div>
  )
}
