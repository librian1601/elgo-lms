import { Users } from 'lucide-react'
import { useMemo } from 'react'
import { Link } from 'react-router'
import { WelcomeDeskDoodle } from '../../../components/illustrations/index.ts'
import { StatusIndicator } from '../../../components/ui/index.ts'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import { MyCoursesSection } from '../../courses/components/MyCoursesSection.tsx'
import {
  formatCapabilityLabel,
  formatContextTypeLabel,
  formatDomainLabel,
  groupCapabilitiesByDomain,
} from '../utils/formatters.ts'

export function DashboardPage() {
  const user = useAuthStore((state) => state.user)
  const canReadUsers = useHasCapability('user:read')
  const { mode } = useTheme()
  const { t, formatDate, formatNumber } = useI18n()

  const capabilityGroups = useMemo(
    () => groupCapabilitiesByDomain(user?.capabilities ?? []),
    [user?.capabilities],
  )

  const extensionContext = useMemo(
    () => ({
      page: 'dashboard',
      themeMode: mode,
      userId: user?.id ?? null,
    }),
    [mode, user?.id],
  )

  if (user === null) {
    return null
  }

  return (
    <div className="space-y-10">
      {/* Editorial Welcome Banner */}
      <section className="rounded-md border border-border bg-surface px-6 py-6 shadow-card sm:px-8 sm:py-7">
        <div className="flex flex-col justify-between gap-6 sm:flex-row sm:items-center">
          <div className="min-w-0 space-y-3">
            <div className="flex flex-wrap items-center gap-3 text-xs text-text-muted">
              <StatusIndicator
                label={
                  user.is_active ? t('dashboard.activeAccount') : t('dashboard.inactiveAccount')
                }
                tone={user.is_active ? 'success' : 'neutral'}
                variant="quiet"
              />
              <span aria-hidden="true" className="text-border">
                /
              </span>
              <span>{t('home.semesterLabel')}</span>
            </div>

            <div className="space-y-1">
              <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
                {t('dashboard.welcomeBack', { name: user.full_name })}
              </h1>
              <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-text-muted">
                <span>@{user.username}</span>
                <span>{user.email}</span>
              </p>
            </div>

            {canReadUsers && (
              <div className="pt-1">
                <Link
                  to="/admin/users"
                  className="inline-flex h-9 items-center justify-center gap-2 rounded-sm border border-border bg-bg px-3.5 text-sm font-medium text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                >
                  <Users className="h-4 w-4 text-primary" aria-hidden="true" />
                  <span>{t('dashboard.manageUsers')}</span>
                </Link>
              </div>
            )}
          </div>

          <WelcomeDeskDoodle className="hidden w-44 shrink-0 sm:block lg:w-52" />
        </div>
      </section>

      <MyCoursesSection />

      {/* Plugin dashboard widgets */}
      <ExtensionSlot
        name="app.dashboard.widgets"
        context={extensionContext}
        className="grid grid-cols-1 gap-6 md:grid-cols-2"
      />

      {/* Roles & Access overview */}
      <section className="grid grid-cols-1 gap-10 border-t border-border pt-8 lg:grid-cols-12">
        <div className="space-y-4 lg:col-span-5">
          <div className="flex items-baseline justify-between border-b border-border pb-2.5">
            <h2 className="font-display text-xl font-medium tracking-tight text-foreground">
              {t('dashboard.assignedRoles')}
            </h2>
            <span className="text-xs tabular-nums text-text-muted">
              {t(user.roles.length === 1 ? 'dashboard.roleCountOne' : 'dashboard.roleCountMany', {
                count: formatNumber(user.roles.length),
              })}
            </span>
          </div>

          {user.roles.length === 0 ? (
            <p className="text-sm text-text-muted">{t('dashboard.noRoles')}</p>
          ) : (
            <ul className="divide-y divide-border">
              {user.roles.map((assignment) => (
                <li
                  key={assignment.id}
                  className="flex items-start justify-between gap-4 py-3.5 first:pt-1"
                >
                  <div className="min-w-0 space-y-0.5">
                    <p className="text-sm font-medium text-foreground">{assignment.role_name}</p>
                    <p className="text-xs text-text-muted">
                      {formatContextTypeLabel(assignment.context_type)}
                    </p>
                  </div>
                  <div className="shrink-0 text-end text-xs text-text-muted">
                    <p>{t('dashboard.assignedOn', { date: formatDate(assignment.created_at) })}</p>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="space-y-4 lg:col-span-7">
          <div className="flex items-baseline justify-between border-b border-border pb-2.5">
            <h2 className="font-display text-xl font-medium tracking-tight text-foreground">
              {t('dashboard.accessPermissions')}
            </h2>
            <span className="text-xs tabular-nums text-text-muted">
              {t('dashboard.grantedCount', { count: formatNumber(user.capabilities.length) })}
            </span>
          </div>

          {capabilityGroups.length === 0 ? (
            <p className="text-sm text-text-muted">{t('dashboard.noPermissions')}</p>
          ) : (
            <dl className="divide-y divide-border">
              {capabilityGroups.map((group) => (
                <div
                  key={group.domain}
                  className="grid grid-cols-1 gap-1.5 py-3 first:pt-1 sm:grid-cols-12 sm:gap-4"
                >
                  <dt className="text-sm font-medium text-foreground sm:col-span-3">
                    {formatDomainLabel(group.domain)}
                  </dt>
                  <dd className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-text-muted sm:col-span-9">
                    {group.capabilities.map((cap) => (
                      <span key={cap} title={cap}>
                        {formatCapabilityLabel(cap)}
                      </span>
                    ))}
                  </dd>
                </div>
              ))}
            </dl>
          )}
        </div>
      </section>
    </div>
  )
}
