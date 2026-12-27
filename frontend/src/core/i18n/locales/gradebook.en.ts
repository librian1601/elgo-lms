import type { GradebookTranslationDictionary } from './gradebook.id.ts'

export const gradebookEnMessages: GradebookTranslationDictionary = {
  'gradebook.heading': 'Grades',
  'gradebook.loading': 'Loading grades…',
  'gradebook.finalGrade': 'Final grade',
  'gradebook.letterGrade': 'Letter',
  'gradebook.source.assignment': 'Assignment',
  'gradebook.source.quiz': 'Quiz',
  'gradebook.source.lesson': 'Lesson',
  'gradebook.source.workshop_submission': 'Workshop (Submission)',
  'gradebook.source.workshop_assessment': 'Workshop (Assessment)',
  'gradebook.source.scorm': 'SCORM package',
  'gradebook.source.manual': 'Manual',

  // Student Gradebook
  'gradebook.student.uncategorized': 'Uncategorized',
  'gradebook.student.notCounted': 'not counted',
  'gradebook.student.notCountedCap': 'Not counted',
  'gradebook.student.weightNote': 'weight {weight}',
  'gradebook.student.gradedAt': 'Graded',
  'gradebook.student.overridden': 'Adjusted by instructor',
  'gradebook.student.feedback': 'Feedback',
  'gradebook.student.notGraded': 'Not graded yet',
  'gradebook.student.formulaCategory':
    'The final grade is the weighted average of categories across graded items.',
  'gradebook.student.formulaItem': 'The final grade is the weighted average of graded items.',
  'gradebook.student.ungradedNote': 'Ungraded items are not counted as zero.',
  'gradebook.student.gradedRatio': '{graded} of {total} items graded.',
  'gradebook.student.empty':
    'No grades in this course yet. Assignment, quiz, lesson, workshop, and SCORM package grades will appear here once graded.',
  'gradebook.student.caption': 'Grade breakdown by category and item',
  'gradebook.student.colItem': 'Item',
  'gradebook.student.colScore': 'Score',
  'gradebook.student.colPercent': 'Percent',
  'gradebook.student.colWeight': 'Weight',
  'gradebook.student.colContribution': 'Contribution',
  'gradebook.student.footnote':
    'Weight is each item’s share of the final grade among graded items. Contribution is the percentage points it adds; the contributions sum to the final grade.',
  'gradebook.student.err403': 'Grades are only available to active participants in this course.',
  'gradebook.student.err404': 'Course not found.',

  // Teacher Gradebook
  'gradebook.teacher.exporting': 'Exporting…',
  'gradebook.teacher.exportCsv': 'Export CSV',
  'gradebook.teacher.exportForbidden': 'You do not have permission to export grades for this course.',
  'gradebook.teacher.maxShort': 'max {score}',
  'gradebook.teacher.shareShort': 'share {percent}%',
  'gradebook.teacher.hiddenShort': 'hidden',
  'gradebook.teacher.cellNotGraded': 'not graded',
  'gradebook.teacher.cellScoreOf': '{score} of {max}',
  'gradebook.teacher.cellOverridden': 'overridden',
  'gradebook.teacher.cellHasFeedback': 'has feedback',
  'gradebook.teacher.summaryStudents': 'active students,',
  'gradebook.teacher.summaryItems': 'grade items. Final grade is weighted by',
  'gradebook.teacher.summaryByCategory': 'categories',
  'gradebook.teacher.summaryByItem': 'items',
  'gradebook.teacher.summaryTail': '; ungraded items are excluded.',
  'gradebook.teacher.manageSettings': 'Manage categories & items',
  'gradebook.teacher.caption': 'Grade matrix: one row per student, one column per grade item',
  'gradebook.teacher.colStudent': 'Student',
  'gradebook.teacher.colFinal': 'Final (%)',
  'gradebook.teacher.colLetter': 'Letter',
  'gradebook.teacher.emptyStudents':
    'No active students yet. Grades will appear here once students enrol.',
  'gradebook.teacher.emptyItemsBase':
    'No grade items yet. Assignments, quizzes, lessons, workshops, and SCORM packages appear automatically once created',
  'gradebook.teacher.emptyItemsManageHint':
    '; manual items can be added via Manage categories & items.',
  'gradebook.teacher.legendOverridden': 'Adjusted by instructor',
  'gradebook.teacher.legendFeedback': 'Has feedback',
  'gradebook.teacher.legendUngraded': '— Not graded',
  'gradebook.teacher.legendClickHint': 'Select any cell to edit score or feedback.',
  'gradebook.teacher.forbidden': 'You do not have permission to view grades for this course.',

  // Entry Override Page
  'gradebook.entry.titleManual': 'Score & Feedback',
  'gradebook.entry.titleOverride': 'Override Score & Feedback',
  'gradebook.entry.desc': '{item} for {student}',
  'gradebook.entry.forbidden': 'You do not have permission to edit grades for this course.',
  'gradebook.entry.notFound':
    'Student or grade item not found. It may have been deleted or the student is no longer active.',
  'gradebook.entry.sourceScoreLabel': 'Score from {source}',
  'gradebook.entry.overriddenAt': 'Overridden',
  'gradebook.entry.scoreLabelManual': 'Score ({range})',
  'gradebook.entry.scoreLabelOverride': 'Override score ({range})',
  'gradebook.entry.hintManual': 'Leave blank to clear the score.',
  'gradebook.entry.hintOverride':
    'Leave blank to use the score from the assignment, quiz, lesson, workshop, or SCORM package. An override is preserved if regraded.',
  'gradebook.entry.scoreRangeError': 'Enter a number from 0 to {max}, up to two decimal places.',

  // Settings Page
  'gradebook.settings.title': 'Manage Categories & Grade Items',
  'gradebook.settings.desc':
    'Each row saves independently. Final grades recalculate automatically after saving.',
  'gradebook.settings.err403': 'You do not have permission to configure grades for this course.',
  'gradebook.settings.err404': 'This record was already deleted. Reload this page.',
  'gradebook.settings.errSourced':
    'Assignment, quiz, lesson, workshop, and SCORM package items are removed automatically when their activity is deleted.',
  'gradebook.settings.required': 'Required.',
  'gradebook.settings.maxChars': 'Maximum {max} characters.',
  'gradebook.settings.rangeAbove':
    'Enter a number greater than {min} up to {max}, with up to two decimals.',
  'gradebook.settings.rangeFrom':
    'Enter a number from {min} to {max}, with up to two decimals.',
  'gradebook.settings.categoriesTitle': 'Categories & weights',
  'gradebook.settings.categoriesDesc':
    'When any category has a weight above 0, final grades use category weights and items outside weighted categories are excluded. Weights are relative and do not need to total 100.',
  'gradebook.settings.colName': 'Name',
  'gradebook.settings.colWeight': 'Weight',
  'gradebook.settings.colShare': 'Share',
  'gradebook.settings.catNameAria': 'Category name',
  'gradebook.settings.catWeightAria': 'Weight for {name}',
  'gradebook.settings.catDeleteAria': 'Delete category {name}',
  'gradebook.settings.catDeleteConfirmMsg':
    'Delete category “{name}”? Items inside remain uncategorized.',
  'gradebook.settings.catDeleteConfirmBtn': 'Delete category',
  'gradebook.settings.totalWeight': 'Total weight',
  'gradebook.settings.totalWeightZeroHint':
    '. With no weighted categories, final grades are calculated from item weights.',
  'gradebook.settings.newCategoryLabel': 'New category',
  'gradebook.settings.newCategoryPlaceholder': 'Enter category name…',
  'gradebook.settings.adding': 'Adding…',
  'gradebook.settings.add': 'Add',
  'gradebook.settings.itemsTitle': 'Grade items',
  'gradebook.settings.itemsDesc':
    'Assignments, quizzes, lessons, workshops, and SCORM packages appear automatically when created or graded. The order here sets the column order in both teacher and student views.',
  'gradebook.settings.emptyItems': 'No grade items yet.',
  'gradebook.settings.itemTitleAria': 'Item title',
  'gradebook.settings.followsActivity': ', title follows its activity',
  'gradebook.settings.moveUpAria': 'Move {title} up',
  'gradebook.settings.moveDownAria': 'Move {title} down',
  'gradebook.settings.deleteItemAria': 'Delete {title}',
  'gradebook.settings.categoryLabel': 'Category',
  'gradebook.settings.maxScoreLabel': 'Max score',
  'gradebook.settings.rescaleHint': 'Existing scores will be rescaled to the new maximum score.',
  'gradebook.settings.hideFromStudents': 'Hide from students',
  'gradebook.settings.hideHint': 'Hidden items are excluded from the final grade.',
  'gradebook.settings.undo': 'Undo',
  'gradebook.settings.deleteItemConfirmMsg': 'Delete “{title}” and all of its grades?',
  'gradebook.settings.deleteItemConfirmBtn': 'Delete item',
  'gradebook.settings.newItemLabel': 'New manual item',
  'gradebook.settings.newItemHint':
    'For manual score components outside assignments, quizzes, lessons, workshops, and SCORM packages.',
  'gradebook.settings.newItemPlaceholder': 'Enter grade item name…',
  'gradebook.settings.addItem': 'Add item',
}
