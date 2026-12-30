export const ADMIN_PORTAL_ROUTE = '/admin/portal'
/** The visual homepage builder (features/homepage/builder). */
export const HOMEPAGE_BUILDER_ROUTE = `${ADMIN_PORTAL_ROUTE}/builder`
export const ADMIN_PORTAL_ANNOUNCEMENTS_ROUTE = '/admin/portal?tab=announcements'
export const ADMIN_PORTAL_AGENDA_ROUTE = '/admin/portal?tab=agenda'

export const NEW_PORTAL_ANNOUNCEMENT_ROUTE = '/admin/portal/announcements/new'

export function editPortalAnnouncementRoute(id: string): string {
  return `/admin/portal/announcements/${encodeURIComponent(id)}/edit`
}

export const NEW_PORTAL_AGENDA_ROUTE = '/admin/portal/agenda/new'

export function editPortalAgendaRoute(id: string): string {
  return `/admin/portal/agenda/${encodeURIComponent(id)}/edit`
}
