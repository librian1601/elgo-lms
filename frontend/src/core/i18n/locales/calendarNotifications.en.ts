import type { calendarNotificationsIdMessages } from './calendarNotifications.id.ts'

export const calendarNotificationsEnMessages: Readonly<
  Record<keyof typeof calendarNotificationsIdMessages, string>
> = {
  // Navigation
  'nav.notifications': 'Notifications',

  // Dynamic Academic Term (Site Settings + Public/Dashboard badges)
  'term.inactiveBadge': 'Inactive term',
  'term.archiveIndicator': 'Archived',
  'theme.livePreviewTermLabel': 'Academic Term',
  'admin.term.title': 'Academic Term',
  'admin.term.hint':
    'Academic term label displayed on the home page and dashboard. Clear the name or turn off visibility to hide the term badge.',
  'admin.term.nameLabel': 'Academic term name',
  'admin.term.namePlaceholder': 'Example: Academic Year 2026/2027 — Term 1',
  'admin.term.nameHint': 'Up to 120 characters.',
  'admin.term.startDateLabel': 'Start date',
  'admin.term.endDateLabel': 'End date',
  'admin.term.dateOrderError': 'End date must be on or after the start date.',
  'admin.term.nameTooLongError': 'Academic term name must be at most 120 characters.',
  'admin.term.activeLabel': 'Active term',
  'admin.term.activeHint':
    'When inactive but still visible, the portal shows a quiet archived indicator.',
  'admin.term.visibleLabel': 'Show on homepage',
  'admin.term.visibleHint': 'Display the academic term badge on the public home page and dashboard.',
  'admin.term.savedNotice': 'Academic term settings saved.',

  // Unified Academic Calendar (/calendar & Dashboard widgets)
  'calendar.pageTitle': 'Academic Calendar',
  'calendar.pageSubtitle':
    'Unified schedule of assignment deadlines, quiz windows, attendance sessions, and portal agenda items across your courses.',
  'calendar.loading': 'Loading academic calendar…',
  'calendar.viewMonth': 'Month',
  'calendar.viewAgenda': 'Agenda List',
  'calendar.viewSwitchAria': 'Calendar view mode',
  'calendar.allCourses': 'All courses',
  'calendar.courseFilterLabel': 'Filter by course',
  'calendar.typeFilterAria': 'Filter event types',
  'calendar.source.assignment_due': 'Assignment Due',
  'calendar.source.quiz_open': 'Quiz Opens',
  'calendar.source.quiz_close': 'Quiz Closes',
  'calendar.source.attendance_session': 'Attendance Session',
  'calendar.source.portal_agenda': 'Portal Agenda',
  'calendar.emptyMonth': 'No scheduled events in this date range.',
  'calendar.emptyDay': 'No scheduled events on this date.',
  'calendar.eventCountOne': '{count} event',
  'calendar.eventCountMany': '{count} events',
  'calendar.moreEvents': '+{count} more',
  'calendar.openCalendar': 'Open full calendar',
  'calendar.openActivity': 'Open activity',
  'calendar.closeDetail': 'Close details',
  'calendar.detailTitle': 'Event Details',
  'calendar.detailCourse': 'Course',
  'calendar.detailStarts': 'Starts',
  'calendar.detailEnds': 'Ends',
  'calendar.detailType': 'Type',
  'calendar.loadError': 'Could not load academic calendar events.',

  // Personal .ics subscription panel
  'calendar.ics.title': 'Calendar Subscription (.ics)',
  'calendar.ics.subtitle':
    'Subscribe to your personal schedule in Google Calendar, Apple Calendar, or Outlook with a private RFC 5545 feed URL.',
  'calendar.ics.activeStatus': 'Subscription link active',
  'calendar.ics.inactiveStatus': 'No subscription link yet',
  'calendar.ics.updatedAt': 'Updated {date}',
  'calendar.ics.generate': 'Create .ics link',
  'calendar.ics.rotate': 'Rotate link',
  'calendar.ics.revoke': 'Revoke link',
  'calendar.ics.copyUrl': 'Copy URL',
  'calendar.ics.copied': 'Copied',
  'calendar.ics.downloadIcs': 'Download .ics file',
  'calendar.ics.oneTimeWarning':
    'Copy this link now. For security, the private URL is shown only once when created or rotated.',
  'calendar.ics.rotateSuccess': 'New subscription link generated. Any previous link was invalidated.',
  'calendar.ics.revokeSuccess': 'Personal .ics subscription link revoked.',
  'calendar.ics.error': 'Could not update calendar subscription link.',

  // Notification Center (Bell, Popover, /notifications, Preferences)
  'notifications.bellAria': 'Notification Center',
  'notifications.bellUnreadAria': 'Notification Center ({count} unread)',
  'notifications.title': 'Notification Center',
  'notifications.subtitle': 'Recent updates from your courses, grades, and portal announcements.',
  'notifications.loading': 'Loading notifications…',
  'notifications.tabInbox': 'Inbox',
  'notifications.tabPreferences': 'Notification Preferences',
  'notifications.filterAll': 'All',
  'notifications.filterUnread': 'Unread',
  'notifications.categoryAll': 'All categories',
  'notifications.categoryFilterLabel': 'Filter notification category',
  'notifications.category.assignment': 'Assignments',
  'notifications.category.quiz': 'Quizzes & Exams',
  'notifications.category.grade': 'Grades',
  'notifications.category.announcement': 'Announcements & Forums',
  'notifications.category.enrollment': 'Course Enrolments',
  'notifications.category.system': 'System',
  'notifications.markRead': 'Mark read',
  'notifications.markAllRead': 'Mark all read',
  'notifications.viewAll': 'View all notifications',
  'notifications.loadMore': 'Load more',
  'notifications.loadingMore': 'Loading…',
  'notifications.emptyTitle': 'No notifications yet',
  'notifications.emptyBody':
    'Updates about assignments, grades, course announcements, and enrolments will appear here.',
  'notifications.emptyUnread': 'You have read all notifications.',
  'notifications.realtimeLive': 'Connected live',
  'notifications.realtimeReconnecting': 'Reconnecting…',
  'notifications.loadError': 'Could not load notifications.',
  'notifications.preferencesTitle': 'Notification Preferences',
  'notifications.preferencesSubtitle':
    'Choose in-app and email delivery for each activity category.',
  'notifications.colCategory': 'Category',
  'notifications.colInApp': 'In-App',
  'notifications.colEmail': 'Email',
  'notifications.smtpDisabledNote':
    'Site SMTP email delivery is currently disabled. Your email preferences are saved and will take effect automatically once an administrator enables SMTP.',
  'notifications.preferencesSaved': 'Notification preferences saved.',
  'notifications.preferencesError': 'Could not save notification preferences.',
  'notifications.manageFromProfile': 'Manage notification preferences',
  'notifications.profileSectionTitle': 'Notifications',
  'notifications.profileSectionDesc':
    'Configure in-app and email alerts for each category.',
}
