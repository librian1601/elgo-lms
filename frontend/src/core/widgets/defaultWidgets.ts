import { MiniAcademicCalendarWidget } from '../../components/layout/widgets/MiniAcademicCalendarWidget.tsx'
import { ProfileQuickActionsWidget } from '../../components/layout/widgets/ProfileQuickActionsWidget.tsx'
import { SystemStatusWidget } from '../../components/layout/widgets/SystemStatusWidget.tsx'
import { UpcomingAgendaWidget } from '../../components/layout/widgets/UpcomingAgendaWidget.tsx'
import { defaultWidgetRegistry } from './widgetRegistry.ts'
import type { WidgetRegistry } from './widgetRegistry.ts'

let defaultsRegistered = false

export function registerDefaultWidgets(registry: WidgetRegistry = defaultWidgetRegistry): void {
  if (registry === defaultWidgetRegistry && defaultsRegistered) {
    return
  }
  if (registry === defaultWidgetRegistry) {
    defaultsRegistered = true
  }

  registry.register({
    id: 'core.profile-quick-actions',
    title: 'Account',
    titleKey: 'widgets.account',
    enabledByDefault: true,
    order: 10,
    component: ProfileQuickActionsWidget,
  })

  registry.register({
    id: 'core.academic-calendar',
    title: 'Academic calendar',
    titleKey: 'widgets.academicCalendar',
    enabledByDefault: true,
    order: 20,
    component: MiniAcademicCalendarWidget,
  })

  registry.register({
    id: 'core.system-status',
    title: 'System status',
    titleKey: 'widgets.systemStatus',
    enabledByDefault: true,
    order: 30,
    requiredCapability: ['user:read', 'system:manage'],
    component: SystemStatusWidget,
  })

  registry.register({
    id: 'core.upcoming-agenda',
    title: 'Upcoming agenda',
    titleKey: 'widgets.upcomingAgenda',
    enabledByDefault: true,
    order: 30,
    isVisible: (capabilities) =>
      !capabilities.includes('user:read') && !capabilities.includes('system:manage'),
    component: UpcomingAgendaWidget,
  })
}
