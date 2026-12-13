import type { PortalTranslationDictionary } from './portal.id.ts'

export const portalEnMessages: PortalTranslationDictionary = {
  // Portal Landing & Widgets
  'portal.announcements.loading': 'Loading announcements…',
  'portal.announcements.emptyTitle': 'No announcements yet',
  'portal.announcements.emptyBody':
    'Official academic announcements will appear here once published by an administrator.',
  'portal.announcements.pinnedBadge': 'Pinned',
  'portal.announcements.newAction': 'New announcement',
  'portal.announcements.editItemAria': 'Edit announcement {title}',

  'portal.agenda.loading': 'Loading academic agenda…',
  'portal.agenda.subtitle': 'Upcoming academic schedule',
  'portal.agenda.upcomingCountOne': '1 upcoming event',
  'portal.agenda.upcomingCount': '{count} upcoming events',
  'portal.agenda.emptyTitle': 'No upcoming agenda items',
  'portal.agenda.emptyBody':
    'Upcoming institutional dates and academic deadlines will appear here once scheduled.',
  'portal.agenda.emptyWidget': 'No upcoming agenda items.',
  'portal.agenda.newAction': 'New agenda item',
  'portal.agenda.editItemAria': 'Edit agenda item {title}',
  'portal.agenda.ongoingLabel': 'In progress',
  'portal.agenda.dateRange': '{start} – {end}',

  // Site Administration -> Portal Content (/admin/portal)
  'portal.admin.nav': 'Announcements & Agenda',
  'portal.admin.title': 'Portal Announcements & Agenda',
  'portal.admin.subtitle':
    'Manage official notices and academic dates shown on the public home page and portal calendar.',
  'portal.admin.tabsAria': 'Portal content sections',
  'portal.admin.tabAnnouncements': 'Announcements',
  'portal.admin.tabAgenda': 'Academic Agenda',
  'portal.admin.createAnnouncement': 'New announcement',
  'portal.admin.createAgenda': 'New agenda item',
  'portal.admin.statusPublished': 'Published',
  'portal.admin.statusDraft': 'Draft',
  'portal.admin.publishAction': 'Publish',
  'portal.admin.unpublishAction': 'Move to draft',
  'portal.admin.pinAction': 'Pin',
  'portal.admin.unpinAction': 'Unpin',
  'portal.admin.actionError': 'Could not update the portal item. Please try again.',
  'portal.admin.colTitle': 'Title',
  'portal.admin.colStatus': 'Status',
  'portal.admin.colUpdated': 'Updated',
  'portal.admin.colSchedule': 'Schedule',
  'portal.admin.colLocation': 'Location',
  'portal.admin.colActions': 'Actions',
  'portal.admin.announcementsCountOne': '1 announcement',
  'portal.admin.announcementsCount': '{count} announcements',
  'portal.admin.agendaCountOne': '1 agenda item',
  'portal.admin.agendaCount': '{count} agenda items',
  'portal.admin.announcementsEmpty':
    'No portal announcements yet. Create the first notice to display it on the home page.',
  'portal.admin.agendaEmpty':
    'No academic agenda items yet. Add scheduled events to show them on the home page and calendar.',
  'portal.admin.deleteAnnouncementTitle': 'Delete announcement',
  'portal.admin.deleteAnnouncementBody':
    'Delete announcement “{title}” from the portal? This action cannot be undone.',
  'portal.admin.deleteAnnouncementConfirm': 'Delete announcement',
  'portal.admin.deleteAgendaTitle': 'Delete agenda item',
  'portal.admin.deleteAgendaBody':
    'Delete agenda item “{title}” from the portal calendar? This action cannot be undone.',
  'portal.admin.deleteAgendaConfirm': 'Delete agenda item',
  'portal.admin.forbidden': 'Only site administrators can manage portal content.',

  // Portal Announcement Form Page
  'portal.announcementForm.createTitle': 'New portal announcement',
  'portal.announcementForm.editTitle': 'Edit portal announcement',
  'portal.announcementForm.createDesc':
    'Published announcements appear immediately on the public portal home page.',
  'portal.announcementForm.editDesc':
    'Update the title, body, publication status, or pin setting for this announcement.',
  'portal.announcementForm.loading': 'Loading announcement…',
  'portal.announcementForm.notFoundTitle': 'Announcement not found',
  'portal.announcementForm.notFoundBody':
    'This announcement may have been deleted or the link you opened is incorrect.',
  'portal.announcementForm.titleLabel': 'Announcement title',
  'portal.announcementForm.titlePlaceholder': 'e.g. Fall Semester Final Examination Schedule…',
  'portal.announcementForm.bodyLabel': 'Announcement body',
  'portal.announcementForm.bodyPlaceholder': 'Write the full announcement message here…',
  'portal.announcementForm.publishedLabel': 'Publish on public home page',
  'portal.announcementForm.publishedHint':
    'When unchecked, the announcement stays as a draft visible only to site administrators.',
  'portal.announcementForm.pinnedLabel': 'Pin to top',
  'portal.announcementForm.pinnedHint':
    'Pinned announcements always appear at the top of the home page list.',
  'portal.announcementForm.submitCreate': 'Save announcement',
  'portal.announcementForm.titleRequired': 'Announcement title is required.',
  'portal.announcementForm.bodyRequired': 'Announcement body is required.',

  // Portal Agenda Form Page
  'portal.agendaForm.createTitle': 'Add academic agenda item',
  'portal.agendaForm.editTitle': 'Edit academic agenda item',
  'portal.agendaForm.createDesc':
    'Schedule an academic event shown on the public home page and portal calendar.',
  'portal.agendaForm.editDesc':
    'Update the schedule, location, description, or publication status of this agenda item.',
  'portal.agendaForm.loading': 'Loading agenda item…',
  'portal.agendaForm.notFoundTitle': 'Agenda item not found',
  'portal.agendaForm.notFoundBody':
    'This agenda item may have been deleted or the link you opened is incorrect.',
  'portal.agendaForm.titleLabel': 'Event / agenda title',
  'portal.agendaForm.titlePlaceholder': 'e.g. Final Examination Period…',
  'portal.agendaForm.startsAtLabel': 'Starts at',
  'portal.agendaForm.endsAtLabel': 'Ends at',
  'portal.agendaForm.enableEndsAt': 'Set end date & time',
  'portal.agendaForm.timezoneHint': 'Times are entered in your local time zone ({tz}).',
  'portal.agendaForm.locationLabel': 'Location / room (optional)',
  'portal.agendaForm.locationPlaceholder': 'e.g. Main Auditorium or Online…',
  'portal.agendaForm.descriptionLabel': 'Description (optional)',
  'portal.agendaForm.descriptionPlaceholder': 'Add a brief note or attendee guidance…',
  'portal.agendaForm.publishedLabel': 'Publish on public home page & calendar',
  'portal.agendaForm.publishedHint':
    'When unchecked, the agenda item stays as a draft hidden from visitors.',
  'portal.agendaForm.submitCreate': 'Save agenda item',
  'portal.agendaForm.titleRequired': 'Agenda title is required.',
  'portal.agendaForm.startsAtRequired': 'Start date and time are required.',
  'portal.agendaForm.endsAtRequired': 'End date and time are required when enabled.',
  'portal.agendaForm.endsAtBeforeStart': 'End time cannot be earlier than start time.',
}
