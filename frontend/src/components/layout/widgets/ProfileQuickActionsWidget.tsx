import { BookOpen, LayoutDashboard, Users } from 'lucide-react'
import { Link } from 'react-router'
import { StatusIndicator } from '../../ui/index.ts'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { WidgetComponentProps } from '../../../core/widgets/widgetRegistry.ts'

function extractInitials(fullName: string): string {
  const parts = fullName.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) {
    return 'U'
  }
  const first = parts[0]?.charAt(0) ?? ''
  const last = parts.length > 1 ? (parts[parts.length - 1]?.charAt(0) ?? '') : ''
  return `${first}${last}`.toUpperCase()
}

export function ProfileQuickActionsWidget({ pathname, onNavigate }: WidgetComponentProps) {
  const { t } = useI18n()
  const user = useAuthStore((state) => state.user)
  const canReadUsers = useHasCapability('user:read')

  if (user === null) {
    return null
  }

  const primaryRole = user.roles[0]?.role_name ?? t('nav.memberRoleFallback')

  return (
    <div className="space-y-4">
      <div className="flex items-start gap-3">
        <span
          aria-hidden="true"
          className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-sm bg-surface-muted font-display text-sm font-semibold text-primary"
        >
          {extractInitials(user.full_name)}
        </span>
        <div className="min-w-0 flex-1 space-y-0.5">
          <p className="truncate text-sm font-semibold text-foreground">{user.full_name}</p>
          <p className="truncate text-xs text-text-muted">{primaryRole}</p>
          <div className="pt-1">
            <StatusIndicator
              label={user.is_active ? t('dashboard.activeAccount') : t('dashboard.inactiveAccount')}
              tone={user.is_active ? 'success' : 'neutral'}
              variant="quiet"
            />
          </div>
        </div>
      </div>

      <nav aria-label={t('widgets.quickActions')} className="space-y-1 border-t border-border pt-3">
        {pathname !== '/dashboard' && (
          <Link
            to="/dashboard"
            onClick={onNavigate}
            className="flex items-center gap-2.5 rounded-sm px-2 py-1.5 text-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <LayoutDashboard className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
            <span>{t('widgets.openDashboard')}</span>
          </Link>
        )}

        {canReadUsers && pathname !== '/admin/users' && (
          <Link
            to="/admin/users"
            onClick={onNavigate}
            className="flex items-center gap-2.5 rounded-sm px-2 py-1.5 text-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <Users className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
            <span>{t('widgets.manageUsers')}</span>
          </Link>
        )}

        <Link
          to="/"
          onClick={onNavigate}
          className="flex items-center gap-2.5 rounded-sm px-2 py-1.5 text-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <BookOpen className="h-4 w-4 shrink-0 text-accent" aria-hidden="true" />
          <span>{t('widgets.viewPublicPortal')}</span>
        </Link>
      </nav>
    </div>
  )
}
