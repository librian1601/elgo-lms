import type { completionIdMessages } from './completion.id.ts'

export const completionEnMessages: Readonly<Record<keyof typeof completionIdMessages, string>> = {
  // Course Workspace tab & progress bar
  'course.tabProgress': 'Progress Report',
  'course.loadingProgress': 'Loading progress report…',
  'completion.progressAria': 'Course completion progress',
  'completion.progressSummary': '{completed} of {total} completed · {percent}%',
  'completion.progressHeading': 'Your course progress',
  'completion.progressAllDone': 'All tracked activities are complete.',

  // Activity row states
  'completion.markDone': 'Mark as done',
  'completion.markedDone': 'Done',
  'completion.markDoneAria': 'Mark {title} as done',
  'completion.markIncompleteAria': 'Mark {title} as not done',
  'completion.autoDone': 'Completed',
  'completion.conditionPrefix': 'To do:',
  'completion.condView': 'View',
  'completion.condSubmit': 'Submit / respond',
  'completion.condGrade': 'Receive a grade',
  'completion.condMinGrade': 'Grade ≥ {min}%',
  'completion.lockedBadge': 'Locked',
  'completion.lockedRequirement': 'Complete first:',
  'completion.prereqCountOne': '1 prerequisite',
  'completion.prereqCountMany': '{count} prerequisites',
  'completion.toggleError': 'Could not update completion status.',

  // Locked detail screen (403 prerequisite_not_met)
  'completion.lockedPageTitle': 'This activity is locked',
  'completion.lockedPageBody':
    'Complete the following prerequisite activities before opening this item.',
  'completion.lockedPageListLabel': 'Unmet prerequisites',
  'completion.lockedOpenPrereq': 'Open activity',

  // Authoring form section (ActivityCreatePage, ActivityEditPage, QuizEditPage)
  'completion.form.sectionTitle': 'Completion & Prerequisites',
  'completion.form.sectionSummaryNone': 'Not tracked · no prerequisites',
  'completion.form.sectionSummaryManual': 'Manual by learner',
  'completion.form.sectionSummaryAuto': 'Automatic',
  'completion.form.sectionSummaryWithPrereqs': '{mode} · {count} prerequisites',
  'completion.form.modeLegend': 'Activity completion tracking',
  'completion.form.modeNoneLabel': 'Do not track completion',
  'completion.form.modeNoneHint': 'This activity is excluded from course progress tracking.',
  'completion.form.modeManualLabel': 'Learners can manually mark as done',
  'completion.form.modeManualHint': 'Participants can toggle completion on their own.',
  'completion.form.modeAutoLabel': 'Complete automatically when conditions are met',
  'completion.form.modeAutoHint':
    'Marked complete automatically once the selected requirements are satisfied.',
  'completion.form.conditionsLegend': 'Automatic completion conditions',
  'completion.form.requireView': 'Learner must view this activity',
  'completion.form.requireSubmit':
    'Learner must submit an assignment, quiz, choice, forum post, feedback, glossary entry, sticky note, wiki page edit, workshop submission/review, database entry, open every page of a content package, or finish a lesson, a SCORM package, or H5P content',
  'completion.form.requireGrade': 'Learner must receive a grade',
  'completion.form.minGradeLabel': 'Minimum passing grade (%) (optional)',
  'completion.form.minGradeHint': 'Leave blank if any grade satisfies completion (0–100).',
  'completion.form.prereqsTitle': 'Prerequisite activities (optional)',
  'completion.form.prereqsHint':
    'Learners must complete every selected activity before they can access this one.',
  'completion.form.prereqsEmpty': 'No other activities in this course can be selected as prerequisites yet.',
  'completion.form.errAutoConditionRequired':
    'Select at least one condition for automatic completion.',
  'completion.form.errMinGradeRange': 'Minimum grade must be between 0 and 100.',
  'completion.form.errPrereqCycle':
    'Prerequisites were rejected because they create a circular dependency.',
  'completion.form.errSaveFailed':
    'The activity was saved, but its completion or prerequisite settings could not be updated.',

  // Instructor Progress Report tab
  'completion.report.title': 'Completion Progress Report',
  'completion.report.subtitle':
    'Track completion across all monitored activities for active learners in this course.',
  'completion.report.disabledTitle': 'Completion tracking is turned off',
  'completion.report.disabledBody':
    'Enable completion tracking in Course Settings to start recording learner progress.',
  'completion.report.noActivitiesTitle': 'No tracked activities yet',
  'completion.report.noActivitiesBody':
    'Configure manual or automatic completion on course activities to populate this report.',
  'completion.report.noStudents': 'No active learners are enrolled in this course yet.',
  'completion.report.searchPlaceholder': 'Search learner name or username…',
  'completion.report.noSearchMatch': 'No learners match “{query}”.',
  'completion.report.colStudent': 'Learner',
  'completion.report.colProgress': 'Progress',
  'completion.report.summaryStudents': 'Active learners',
  'completion.report.summaryTracked': 'Tracked activities',
  'completion.report.summaryAverage': 'Average progress',
  'completion.report.summaryFullyDone': '100% complete',
  'completion.report.statusDoneAria': '{student} completed {activity}',
  'completion.report.statusIncompleteAria': '{student} has not completed {activity}',
  'completion.report.loadError': 'Could not load the course completion report.',

  // Background Jobs & Async Worker UI
  'jobs.sectionTitle': 'Background Worker Queue (Redis)',
  'jobs.sectionDesc':
    'Durable asynchronous jobs for bulk imports, large cohort sync fan-out, and scheduled orphan file cleanup.',
  'jobs.countQueued': 'Queued',
  'jobs.countRunning': 'Running',
  'jobs.countCompleted': 'Completed',
  'jobs.countFailed': 'Failed',
  'jobs.colType': 'Job type',
  'jobs.colStatus': 'Status',
  'jobs.colAttempts': 'Attempts',
  'jobs.colUpdated': 'Updated',
  'jobs.statusQueued': 'Queued',
  'jobs.statusRunning': 'Running',
  'jobs.statusCompleted': 'Completed',
  'jobs.statusFailed': 'Failed',
  'jobs.typeUserImport': 'Bulk User CSV Import',
  'jobs.typeCohortSync': 'Cohort Sync Fan-Out',
  'jobs.typeOrphanCleanup': 'Orphan File Cleanup',
  'jobs.empty': 'No background jobs recorded yet.',
  'jobs.loadError': 'Could not load background worker jobs.',

  // Async mode on User Import Page
  'users.import.asyncToggleLabel': 'Process in background (Redis Worker)',
  'users.import.asyncToggleHint':
    'Recommended for large files to avoid blocking requests. For security, auto-generated passwords are not persisted in background job history.',
  'users.import.asyncEnqueued': 'Import job queued for background processing.',
  'users.import.asyncPolling': 'Processing import in worker ({status})…',
  'users.import.asyncCompletedTitle': 'Background import completed',
  'users.import.asyncCompletedDesc':
    'Worker processed {total} rows ({created} created, {skipped} skipped, {failed} failed).',
  'users.import.asyncFailedTitle': 'Background import failed',
  'users.import.asyncJobId': 'Job ID: {id}',
}
