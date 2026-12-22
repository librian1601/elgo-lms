import type { TrashTranslationDictionary } from './trash.id.ts'

export const trashEnMessages: TrashTranslationDictionary = {
  'admin.navTrash': 'Trash & Storage',

  'admin.trash.shortcutTitle': 'Trash & Storage',
  'admin.trash.shortcutBody':
    'Restore deleted courses, sections, activities, categories and accounts, purge them for good to free space, and clean up orphaned files.',
  'admin.trash.shortcutAction': 'Open Trash & Storage',

  'admin.trash.title': 'Trash & Storage',
  'admin.trash.subtitle':
    'Deleted items wait here with their files. Restore them after a mistake, or purge them for good to free storage space.',

  'admin.trash.metricItems': 'Items in trash',
  'admin.trash.metricReclaimable': 'Reclaimable space',
  'admin.trash.metricReclaimableHint':
    'Estimated from recorded file sizes; cover images and profile pictures are not counted.',
  'admin.trash.metricRetention': 'Automatic purge',
  'admin.trash.retentionOff': 'Off — manual only',
  'admin.trash.retentionOn': 'After {days} days',

  'admin.trash.retentionTitle': 'Trash retention',
  'admin.trash.retentionHint':
    'Items kept in the trash longer than this are purged automatically every hour. Items other records still use are skipped.',
  'admin.trash.retentionLabel': 'Purge automatically',
  'admin.trash.retentionPresetOff': 'Off',
  'admin.trash.retentionPresetDays': '{days} days',
  'admin.trash.retentionCustom': 'Custom: {days} days',
  'admin.trash.retentionSave': 'Save',
  'admin.trash.retentionSaved': 'Trash retention saved.',
  'admin.trash.retentionUpdatedAt': 'Last changed {date}',

  'admin.trash.cleanupTitle': 'Orphaned files in storage',
  'admin.trash.cleanupHint':
    'Deletes files no record refers to any more, such as leftovers of failed uploads. Files of items in the trash stay safe, and so do files uploaded just now.',
  'admin.trash.cleanupAction': 'Clean Up Orphaned Files Now',
  'admin.trash.cleanupQueued': 'Waiting in the queue…',
  'admin.trash.cleanupRunning': 'Cleaning up…',
  'admin.trash.cleanupDone': 'Cleanup finished',
  'admin.trash.cleanupFailed': 'Cleanup failed: {message}',
  'admin.trash.cleanupSummary':
    '{scanned} files checked · {deleted} deleted ({bytes}) · {recent} too recent · {failed} could not be deleted',

  'admin.trash.filterLabel': 'Filter by type',
  'admin.trash.filterAll': 'All',
  'admin.trash.typeCourse': 'Course',
  'admin.trash.typeSection': 'Section',
  'admin.trash.typeActivity': 'Activity',
  'admin.trash.typeCategory': 'Category',
  'admin.trash.typeUser': 'User',
  'admin.trash.searchLabel': 'Search the trash',
  'admin.trash.searchPlaceholder': 'Search names, codes or emails…',
  'admin.trash.emptyAction': 'Empty Trash',

  'admin.trash.colName': 'Name & Details',
  'admin.trash.colType': 'Type',
  'admin.trash.colParent': 'Context/Parent',
  'admin.trash.colDeletedAt': 'Deleted On',
  'admin.trash.colSize': 'Estimated Size',
  'admin.trash.colActions': 'Actions',
  'admin.trash.restoreAction': 'Restore',
  'admin.trash.purgeAction': 'Delete Permanently',
  'admin.trash.loading': 'Loading the trash…',
  'admin.trash.loadError': 'Could not load the trash.',
  'admin.trash.emptyState': 'The trash is empty. Deleted items will appear here.',
  'admin.trash.noMatches': 'No items match this search or filter.',
  'admin.trash.pageInfo': '{from}–{to} of {total}',
  'admin.trash.restored': '“{title}” was restored.',
  'admin.trash.purged': '“{title}” was deleted permanently; {bytes} freed.',

  'admin.trash.purgeDialogTitle': 'Delete permanently?',
  'admin.trash.purgeDialogBody':
    '“{title}”, everything in it and its stored files will be deleted forever. This cannot be undone.',
  'admin.trash.purgeDialogFiles': 'Estimated space freed: {bytes}',

  'admin.trash.emptyDialogTitle': 'Empty the trash?',
  'admin.trash.emptyDialogBody':
    '{count} items and their stored files will be deleted forever. Items other records still use are skipped and stay in the trash.',
  'admin.trash.emptyDialogScope': 'Only items of type {type}.',
  'admin.trash.emptyConfirmLabel': 'Type {word} to confirm',
  'admin.trash.emptyConfirmWord': 'EMPTY',
  'admin.trash.emptyRunning': 'Emptying the trash…',
  'admin.trash.emptyResult': '{purged} items deleted permanently, {skipped} skipped, {bytes} freed.',
  'admin.trash.emptySkippedTitle': 'Skipped items',
  'admin.trash.emptySkippedMore': 'and {count} more.',

  'admin.trash.error.parentDeleted': 'Its parent is still in the trash. Restore the parent first.',
  'admin.trash.error.codeConflict': 'Another active course already uses this course code.',
  'admin.trash.error.slugConflict': 'Another active category already uses this slug.',
  'admin.trash.error.emailConflict': 'Another active account already uses this email address.',
  'admin.trash.error.usernameConflict': 'Another active account already uses this username.',
  'admin.trash.error.entityInUse':
    'Other records still use it (such as courses, activities or questions it created), so it cannot be deleted permanently yet.',
  'admin.trash.error.purgeFailed': 'Something went wrong while deleting this item permanently.',
  'admin.trash.error.notFound': 'This item is no longer in the trash.',
  'admin.trash.error.cleanupUnavailable':
    'This storage driver does not support cleaning up orphaned files.',
  'admin.trash.error.generic': 'The action failed. Please try again.',
}
