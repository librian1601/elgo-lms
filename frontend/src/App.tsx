import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useMemo } from 'react'
import { API_BASE_URL, ApiError, useHealthQuery } from './api/client.ts'
import type { DependencyStatus, HealthStatus } from './api/client.ts'
import { ExtensionSlot } from './core/plugins/ExtensionSlot.tsx'
import { ThemeProvider, useTheme } from './core/theme/index.ts'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      refetchOnWindowFocus: false,
    },
  },
})

function formatUtcTimestamp(timestamp: string): string {
  const parsed = new Date(timestamp)
  if (Number.isNaN(parsed.getTime())) {
    return timestamp
  }
  return parsed.toISOString().replace('T', ' ').replace(/\.\d{3}Z$/, ' UTC')
}

interface DependencyCardProps {
  readonly label: string
  readonly description: string
  readonly status: DependencyStatus
}

function DependencyCard({ label, description, status }: DependencyCardProps) {
  const isUp = status === 'up'

  return (
    <div className="flex items-start justify-between gap-4 rounded-md border border-border bg-surface-muted p-4">
      <div className="space-y-1">
        <p className="text-sm font-semibold text-foreground">{label}</p>
        <p className="text-xs text-text-muted">{description}</p>
      </div>
      <span
        className={
          isUp
            ? 'inline-flex items-center gap-1.5 rounded-sm bg-success-soft px-2.5 py-1 text-xs font-semibold uppercase tracking-wide text-success-foreground'
            : 'inline-flex items-center gap-1.5 rounded-sm bg-danger-soft px-2.5 py-1 text-xs font-semibold uppercase tracking-wide text-danger-foreground'
        }
      >
        <span
          aria-hidden="true"
          className={isUp ? 'h-2 w-2 rounded-full bg-success' : 'h-2 w-2 rounded-full bg-danger'}
        />
        {status}
      </span>
    </div>
  )
}

function OverallStatusBadge({ status }: { readonly status: HealthStatus }) {
  const isOk = status === 'ok'

  return (
    <span
      className={
        isOk
          ? 'inline-flex items-center gap-2 rounded-sm bg-success-soft px-3 py-1 text-xs font-semibold uppercase tracking-wide text-success-foreground'
          : 'inline-flex items-center gap-2 rounded-sm bg-warning-soft px-3 py-1 text-xs font-semibold uppercase tracking-wide text-warning-foreground'
      }
    >
      <span
        aria-hidden="true"
        className={isOk ? 'h-2 w-2 rounded-full bg-success' : 'h-2 w-2 rounded-full bg-warning'}
      />
      {isOk ? 'Operational (ok)' : 'Degraded (503)'}
    </span>
  )
}

function SystemStatusPage() {
  const { mode, toggleMode } = useTheme()
  const { data, error, isPending, isError, isFetching, refetch } = useHealthQuery()

  const extensionContext = useMemo(
    () => ({
      page: 'system-status',
      themeMode: mode,
      healthStatus: data?.status ?? null,
    }),
    [data?.status, mode],
  )

  const errorMessage =
    error instanceof ApiError
      ? `${error.message} (HTTP ${error.status}, code: ${error.code})`
      : error instanceof Error
        ? error.message
        : 'Unable to reach the backend health endpoint.'

  return (
    <div className="min-h-screen bg-bg text-foreground transition-colors">
      <header className="border-b border-border bg-surface">
        <div className="mx-auto flex max-w-4xl items-center justify-between gap-4 px-6 py-4">
          <div className="flex items-center gap-3">
            <div
              aria-hidden="true"
              className="flex h-9 w-9 items-center justify-center rounded-md bg-primary text-sm font-bold text-primary-foreground shadow-sm"
            >
              EL
            </div>
            <div>
              <p className="text-base font-semibold leading-tight text-foreground">elgo-lms</p>
              <p className="text-xs text-text-muted">
                Realtime-First Learning Management System
              </p>
            </div>
          </div>

          <button
            type="button"
            onClick={toggleMode}
            aria-label={`Switch to ${mode === 'dark' ? 'light' : 'dark'} theme`}
            className="inline-flex cursor-pointer items-center gap-2 rounded-md border border-border bg-surface-muted px-3.5 py-2 text-xs font-medium text-foreground transition-colors hover:border-primary"
          >
            <span aria-hidden="true" className="text-sm leading-none">
              {mode === 'dark' ? '☀' : '☾'}
            </span>
            <span>{mode === 'dark' ? 'Light mode' : 'Dark mode'}</span>
          </button>
        </div>
      </header>

      <main className="mx-auto max-w-4xl space-y-6 px-6 py-10">
        <section className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
          <div className="space-y-1.5">
            <h1 className="text-2xl font-bold tracking-tight text-foreground">
              System Health &amp; Readiness
            </h1>
            <p className="text-sm text-text-muted">
              Live connectivity probe from{' '}
              <code className="rounded-sm bg-surface-muted px-1.5 py-0.5 font-mono text-xs text-foreground">
                GET /api/v1/health
              </code>
            </p>
          </div>

          <button
            type="button"
            onClick={() => {
              void refetch()
            }}
            disabled={isFetching}
            className="inline-flex cursor-pointer items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground shadow-sm transition-colors hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-60"
          >
            {isFetching ? 'Checking…' : 'Refresh status'}
          </button>
        </section>

        <section
          aria-live="polite"
          className="rounded-lg border border-border bg-surface p-6 shadow-md"
        >
          {isPending ? (
            <div className="space-y-5">
              <div className="flex items-center justify-between gap-4">
                <div className="space-y-1">
                  <p className="text-sm font-semibold text-foreground">Backend API Server</p>
                  <p className="text-xs text-text-muted">Connecting to {API_BASE_URL}…</p>
                </div>
                <span className="rounded-sm bg-surface-muted px-3 py-1 text-xs font-medium text-text-muted">
                  Loading…
                </span>
              </div>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div className="h-20 animate-pulse rounded-md bg-surface-muted" />
                <div className="h-20 animate-pulse rounded-md bg-surface-muted" />
              </div>
            </div>
          ) : isError ? (
            <div className="space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="space-y-1">
                  <h2 className="text-base font-semibold text-foreground">
                    Backend Unreachable
                  </h2>
                  <p className="text-xs text-text-muted">Target: {API_BASE_URL}/api/v1/health</p>
                </div>
                <span className="inline-flex items-center gap-2 rounded-sm bg-danger-soft px-3 py-1 text-xs font-semibold uppercase tracking-wide text-danger-foreground">
                  <span aria-hidden="true" className="h-2 w-2 rounded-full bg-danger" />
                  Error
                </span>
              </div>

              <div className="rounded-md border border-danger bg-danger-soft p-4 text-sm text-danger-foreground">
                <p className="font-medium">Health check failed</p>
                <p className="mt-1 font-mono text-xs">{errorMessage}</p>
              </div>
            </div>
          ) : (
            <div className="space-y-6">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border pb-4">
                <div className="space-y-1">
                  <h2 className="text-base font-semibold text-foreground">Backend API Server</h2>
                  <p className="text-xs text-text-muted">
                    Contract-first Go service ({API_BASE_URL})
                  </p>
                </div>
                <OverallStatusBadge status={data.status} />
              </div>

              {data.status === 'degraded' && (
                <div className="rounded-md border border-warning bg-warning-soft p-3.5 text-sm text-warning-foreground">
                  The API server responded with <span className="font-mono font-semibold">503</span>{' '}
                  because one or more backing dependencies are currently down.
                </div>
              )}

              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <DependencyCard
                  label="PostgreSQL Database"
                  description="Primary relational store (pgx/v5)"
                  status={data.database}
                />
                <DependencyCard
                  label="Redis"
                  description="Cache, sessions, and realtime Pub/Sub"
                  status={data.redis}
                />
              </div>

              <dl className="grid grid-cols-1 gap-3 border-t border-border pt-4 text-xs text-text-muted sm:grid-cols-2">
                <div className="flex items-center justify-between gap-2 sm:justify-start">
                  <dt className="font-medium text-foreground">Server Timestamp (UTC):</dt>
                  <dd className="font-mono">{formatUtcTimestamp(data.timestamp)}</dd>
                </div>
                <div className="flex items-center justify-between gap-2 sm:justify-end">
                  <dt className="font-medium text-foreground">Active Theme:</dt>
                  <dd className="font-mono uppercase">{mode}</dd>
                </div>
              </dl>
            </div>
          )}
        </section>

        <ExtensionSlot
          name="app.dashboard.widgets"
          context={extensionContext}
          className="grid grid-cols-1 gap-4 sm:grid-cols-2"
        />
      </main>
    </div>
  )
}

function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <SystemStatusPage />
      </ThemeProvider>
    </QueryClientProvider>
  )
}

export default App
