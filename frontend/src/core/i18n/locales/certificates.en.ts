import type { certificatesIdMessages } from './certificates.id.ts'

export const certificatesEnMessages: Readonly<
  Record<keyof typeof certificatesIdMessages, string>
> = {
  // Navigation
  'nav.certificates': 'Certificates',
  'course.tabCertificates': 'Certificates',
  'course.loadingCertificates': 'Loading certificates…',

  // Shared
  'certificates.loading': 'Loading certificates…',
  'certificates.status.valid': 'Valid',
  'certificates.status.revoked': 'Revoked',
  'certificates.download': 'Download PDF',
  'certificates.downloading': 'Downloading…',
  'certificates.downloadAria': 'Download PDF, certificate of {name}',
  'certificates.viewVerification': 'View verification',
  'certificates.viewVerificationAria': 'View verification of the certificate of {name}',
  'certificates.copyLink': 'Copy verification link',
  'certificates.linkCopied': 'Link copied',
  'certificates.copyFailed': 'The link could not be copied. Copy it from the verification page.',
  'certificates.codeLabel': 'Certificate code',
  'certificates.completedOn': 'Completed {date}',
  'certificates.issuedOn': 'Issued {date}',
  'certificates.finalGrade': 'Final grade {grade}',
  'certificates.revokedNotice': 'This certificate was revoked on {date}. Reason: {reason}',
  'certificates.error.revoked': 'This certificate has been revoked and cannot be downloaded.',
  'certificates.error.disabled':
    'Certificates are not enabled in this course. Enable them in the certificate template and save.',
  'certificates.error.alreadyRevoked': 'This certificate is already revoked. Reload the list.',
  'certificates.error.notRevoked': 'This certificate is not revoked. Reload the list.',

  // My certificates
  'certificates.mine.title': 'My Certificates',
  'certificates.mine.intro':
    'Certificates from every course you have completed. Anyone can check them with the QR code or on the verification page.',
  'certificates.mine.emptyTitle': 'No certificates yet',
  'certificates.mine.empty':
    'Certificates appear here after you complete a course that issues them.',
  'certificates.mine.openCourses': 'Open My Courses',
  'certificates.mine.openCourse': 'Open course',

  // Learner view inside a course
  'certificates.learner.title': 'Your certificate',
  'certificates.learner.intro':
    'Download the official document or share its verification link. The link opens without an account.',
  'certificates.learner.notIssued':
    'Your certificate for this course has not been issued yet. Complete every required activity first.',
  'certificates.learner.notEnabled': 'This course does not issue certificates.',

  // Staff views inside a course
  'certificates.views.aria': 'Certificate sections',
  'certificates.views.issued': 'Issued Certificates',
  'certificates.views.template': 'Certificate Template',

  // Issued certificates
  'certificates.issued.intro':
    'The content of a certificate is fixed when it is issued. Later changes to a student name, the course title or grades do not alter existing certificates.',
  'certificates.issued.count': '{count} certificates',
  'certificates.issued.issue': 'Issue Manually',
  'certificates.issued.disabledNotice':
    'Certificates are not enabled in this course, so none can be issued yet.',
  'certificates.issued.disabledNoticeAction': 'Set up the template',
  'certificates.issued.searchLabel': 'Search by name or code',
  'certificates.issued.noMatch': 'No certificate matches "{query}".',
  'certificates.issued.empty': 'No certificates have been issued in this course.',
  'certificates.issued.colRecipient': 'Student',
  'certificates.issued.colCode': 'Code',
  'certificates.issued.colCompleted': 'Completed',
  'certificates.issued.colIssued': 'Issued',
  'certificates.issued.colStatus': 'Status',
  'certificates.issued.colActions': 'Actions',
  'certificates.issued.auto': 'Automatic',
  'certificates.issued.manual': 'Manual',
  'certificates.issued.gradeShort': 'Grade {grade}',
  'certificates.issued.revoke': 'Revoke',
  'certificates.issued.revokeAria': 'Revoke the certificate of {name}',
  'certificates.issued.reinstate': 'Reinstate',
  'certificates.issued.reinstateAria': 'Reinstate the certificate of {name}',
  'certificates.issued.revokedDone': 'The certificate of {name} was revoked.',
  'certificates.issued.reinstatedDone': 'The certificate of {name} is valid again.',

  // Revoke and reinstate
  'certificates.revoke.title': 'Revoke this certificate?',
  'certificates.revoke.body':
    'The verification page will show the certificate of {name} ({code}) as revoked, and the student can no longer download it. You can reinstate it at any time.',
  'certificates.revoke.reasonLabel': 'Reason for revoking',
  'certificates.revoke.reasonHint':
    'This reason is shown on the verification page, which anyone can open. Do not include personal data.',
  'certificates.revoke.reasonRequired': 'Enter a reason.',
  'certificates.revoke.reasonTooLong': 'The reason can have at most 500 characters.',
  'certificates.revoke.confirm': 'Revoke Certificate',
  'certificates.revoke.pending': 'Revoking…',
  'certificates.reinstate.title': 'Reinstate this certificate?',
  'certificates.reinstate.body':
    'The certificate of {name} ({code}) becomes valid again with the same code, and the student can download it.',
  'certificates.reinstate.confirm': 'Reinstate Certificate',
  'certificates.reinstate.pending': 'Reinstating…',

  // Manual issuing
  'certificates.issue.title': 'Issue certificates',
  'certificates.issue.description':
    'Select the students. A certificate can be issued even if a student has not completed every activity.',
  'certificates.issue.searchLabel': 'Search students',
  'certificates.issue.loading': 'Loading students…',
  'certificates.issue.empty': 'There are no students in this course yet.',
  'certificates.issue.noMatch': 'No student matches "{query}".',
  'certificates.issue.selectCompleted': 'Select those who completed ({count})',
  'certificates.issue.clear': 'Clear selection',
  'certificates.issue.studentsLegend': 'Students',
  'certificates.issue.hasCertificate': 'Already has a certificate',
  'certificates.issue.wasRevoked': 'Revoked; will be reinstated',
  'certificates.issue.completed': 'Course completed',
  'certificates.issue.notCompleted': 'Not completed',
  'certificates.issue.unavailableAccount': 'Account unavailable',
  'certificates.issue.confirm': 'Issue ({count})',
  'certificates.issue.pending': 'Issuing…',
  'certificates.issue.result':
    '{issued} certificates issued, {reinstated} reinstated, {existing} already existed.',

  // Template editor
  'certificates.editor.loading': 'Loading the template editor…',
  'certificates.editor.settingsTitle': 'Issuing',
  'certificates.editor.enabledLabel': 'Enable certificates',
  'certificates.editor.enabledHint': 'Without this, no certificates are issued in this course.',
  'certificates.editor.autoLabel': 'Issue automatically when the course is completed',
  'certificates.editor.autoHint':
    'Students who completed the course before this was enabled need a manually issued certificate.',
  'certificates.editor.completionOff':
    'Completion tracking is off in this course, so automatic issuing will not run. Turn it on in the course settings.',
  'certificates.editor.titleLabel': 'PDF document title',
  'certificates.editor.titleHint': 'Leave empty to use the course title.',
  'certificates.editor.prefixLabel': 'Code prefix',
  'certificates.editor.prefixHint': 'Example: {example}. Applies to new certificates.',
  'certificates.editor.orientationLabel': 'Orientation',
  'certificates.editor.orientation.landscape': 'Landscape (A4)',
  'certificates.editor.orientation.portrait': 'Portrait (A4)',
  'certificates.editor.canvasTitle': 'Layout',
  'certificates.editor.canvasHint':
    'Drag elements on the page, or select one and move it with the arrow keys. Hold Shift for larger steps.',
  'certificates.editor.canvasAria': 'Certificate page',
  'certificates.editor.canvasNote':
    'This canvas is an approximation. The PDF preview shows the actual printed result.',
  'certificates.editor.elementAria': '{name}, position X {x}%, Y {y}%',
  'certificates.editor.uploadBackground': 'Upload Background',
  'certificates.editor.replaceBackground': 'Replace Background',
  'certificates.editor.uploadingBackground': 'Uploading…',
  'certificates.editor.removeBackground': 'Remove Background',
  'certificates.editor.backgroundHint':
    'PNG or JPG, at most 10 MB. The image fills the whole page; use the A4 ratio so that it is not stretched.',
  'certificates.editor.backgroundError': 'The background image could not be loaded.',
  'certificates.editor.backgroundSaved': 'Background image saved.',
  'certificates.editor.backgroundRemoved': 'Background image removed.',
  'certificates.editor.backgroundRemoveTitle': 'Remove the background image?',
  'certificates.editor.backgroundRemoveBody':
    'The image is removed right away and certificates use the built-in frame, including those already issued.',
  'certificates.editor.backgroundRemoving': 'Removing…',
  'certificates.editor.backgroundFile.type': 'Choose a PNG or JPG file.',
  'certificates.editor.backgroundFile.size': 'The image can be at most 10 MB.',
  'certificates.editor.backgroundFile.empty': 'The file is empty.',
  'certificates.editor.backgroundFile.invalid':
    'The image was rejected. Make sure the PNG or JPG file is intact and no side is longer than 4096 pixels.',
  'certificates.editor.preview': 'Preview PDF',
  'certificates.editor.previewing': 'Preparing the PDF…',
  'certificates.editor.reset': 'Reset to Default Layout',
  'certificates.editor.resetTitle': 'Reset the layout?',
  'certificates.editor.resetBody':
    'Every element returns to the built-in arrangement. The background image and the other settings stay as they are, and the result applies only after you save.',
  'certificates.editor.save': 'Save Template',
  'certificates.editor.saving': 'Saving…',
  'certificates.editor.saved': 'Certificate template saved.',
  'certificates.editor.designNotice':
    'This design is also used when an issued certificate is downloaded again. Its content stays the same.',
  'certificates.editor.invalid': 'Fix the marked fields before continuing.',

  // Second page: grade transcript
  'certificates.transcript.title': 'Second Page: Grade Transcript & Descriptor (Optional)',
  'certificates.transcript.enabledLabel': 'Include a second page (Grade Transcript)',
  'certificates.transcript.enabledHint':
    'The PDF gets another page with the student’s grades. The public verification page still shows no grades.',
  'certificates.transcript.modeLegend': 'Content of the second page',
  'certificates.transcript.mode.detailed': 'Detailed',
  'certificates.transcript.mode.detailedHint':
    'Every grade component, plus the total and its descriptor.',
  'certificates.transcript.mode.summary': 'Summary',
  'certificates.transcript.mode.summaryHint': 'Only the total grade and its descriptor.',
  'certificates.transcript.titleLabel': 'Title of the second page',
  'certificates.transcript.titleHint': 'Leave empty to use the default title.',
  'certificates.transcript.showLetter': 'Show letter grades',
  'certificates.transcript.showPredicate': 'Show descriptors',
  'certificates.transcript.showWeights': 'Show component weights',
  'certificates.transcript.scaleTitle': 'Letter Grade & Descriptor Scale',
  'certificates.transcript.scaleHint':
    'Each grade takes the highest row it reaches. This scale is for certificates only, separate from the letters in the gradebook, and applies to new certificates.',
  'certificates.transcript.scaleFirstPage':
    'This scale decides the letter grade and descriptor that you placed on the first page.',
  'certificates.transcript.colMinimum': 'Min. grade (%)',
  'certificates.transcript.colLetter': 'Letter',
  'certificates.transcript.colPredicate': 'Descriptor',
  'certificates.transcript.colActions': 'Actions',
  'certificates.transcript.minimumAria': 'Minimum grade, row {row}',
  'certificates.transcript.letterAria': 'Letter, row {row}',
  'certificates.transcript.predicateAria': 'Descriptor, row {row}',
  'certificates.transcript.removeAria': 'Remove row {row}',
  'certificates.transcript.addBand': 'Add row',
  'certificates.transcript.resetScale': 'Reset to default scale',
  'certificates.transcript.limit': 'At most {max} rows.',
  'certificates.transcript.gap':
    'Grades below {min}% get no letter and no descriptor. Add a row with a minimum of 0 to cover every grade.',

  // Inspector
  'certificates.inspector.elementsTitle': 'Elements',
  'certificates.inspector.addLabel': 'Add',
  'certificates.inspector.limit': 'At most 30 elements.',
  'certificates.inspector.show': 'Show {name}',
  'certificates.inspector.hide': 'Hide {name}',
  'certificates.inspector.hidden': 'Hidden',
  'certificates.inspector.propertiesTitle': 'Properties',
  'certificates.inspector.none': 'Select an element on the page or in the list to change it.',
  'certificates.inspector.text': 'Text',
  'certificates.inspector.prefixText': 'Text before the value',
  'certificates.inspector.prefixTextHint': 'Optional. Not printed when the value is empty.',
  'certificates.inspector.x': 'Position X (%)',
  'certificates.inspector.y': 'Position Y (%)',
  'certificates.inspector.width': 'Width (%)',
  'certificates.inspector.size': 'Size (%)',
  'certificates.inspector.fontSize': 'Font size (pt)',
  'certificates.inspector.font': 'Font',
  'certificates.inspector.font.sans': 'Sans',
  'certificates.inspector.font.sans_bold': 'Sans bold',
  'certificates.inspector.font.mono': 'Mono',
  'certificates.inspector.align': 'Alignment',
  'certificates.inspector.align.left': 'Left',
  'certificates.inspector.align.center': 'Center',
  'certificates.inspector.align.right': 'Right',
  'certificates.inspector.color': 'Text color',
  'certificates.inspector.colorPicker': 'Choose the text color',
  'certificates.inspector.visible': 'Shown on the certificate',
  'certificates.inspector.center': 'Center horizontally',
  'certificates.inspector.remove': 'Remove element',
  'certificates.inspector.range': 'Enter a number from {min} to {max}.',
  'certificates.inspector.key.studentName': 'Student name',
  'certificates.inspector.key.courseTitle': 'Course title',
  'certificates.inspector.key.completionDate': 'Completion date',
  'certificates.inspector.key.finalGrade': 'Final grade',
  'certificates.inspector.key.finalLetter': 'Letter grade',
  'certificates.inspector.key.finalPredicate': 'Descriptor',
  'certificates.inspector.key.code': 'Certificate code',
  'certificates.inspector.key.qr': 'QR code',
  'certificates.inspector.key.text': 'Free text',
  'certificates.inspector.newText': 'New text',
  'certificates.sample.studentName': 'Full Name of the Student',

  // Validation
  'certificates.validation.titleTooLong': 'The title can have at most 200 characters.',
  'certificates.validation.prefixInvalid': 'Use 1 to 16 letters or digits.',
  'certificates.validation.tooManyElements': 'At most 30 elements.',
  'certificates.validation.textRequired': 'Enter a text, or remove this element.',
  'certificates.validation.textTooLong': 'The text can have at most 200 characters.',
  'certificates.validation.colorInvalid': 'Use the format #RRGGBB, such as #1F2933.',
  'certificates.validation.positionInvalid': 'The element reaches outside the page.',
  'certificates.validation.transcriptTitleTooLong': 'The title can have at most 120 characters.',
  'certificates.validation.tooManyBands': 'At most 12 rows.',
  'certificates.validation.bandScoreInvalid': 'Enter a number from 0 to 100.',
  'certificates.validation.bandScoreTaken': 'Another row already uses this.',
  'certificates.validation.bandBlank': 'Enter a letter or a descriptor.',
  'certificates.validation.letterTooLong': 'At most 10 characters.',
  'certificates.validation.predicateTooLong': 'At most 60 characters.',
  'certificates.validation.fontSizeInvalid': 'Font size from 8 to 72 pt.',

  // Public verification
  'certificates.verify.title': 'Certificate Verification',
  'certificates.verify.intro':
    'Enter the code printed on a certificate to check that it is genuine.',
  'certificates.verify.codeLabel': 'Certificate code',
  'certificates.verify.codeHint': 'Example: ELGO-2026-7KQ2MX9D',
  'certificates.verify.codeInvalid':
    'The code is incomplete or mistyped. It looks like ELGO-2026-7KQ2MX9D.',
  'certificates.verify.submit': 'Check',
  'certificates.verify.checking': 'Checking the certificate…',
  'certificates.verify.validTitle': 'Valid Certificate',
  'certificates.verify.validBody': 'This certificate is on record and was issued by {institution}.',
  'certificates.verify.validBodyPlain': 'This certificate is on record and still valid.',
  'certificates.verify.revokedTitle': 'Certificate Revoked',
  'certificates.verify.revokedBody':
    'This certificate was issued in the past, but it is no longer valid.',
  'certificates.verify.notFoundTitle': 'Code Not Found',
  'certificates.verify.notFoundBody':
    'There is no certificate with this code. Check every character on the document again.',
  'certificates.verify.rateLimited':
    'Too many checks from your network. Wait a minute and try again.',
  'certificates.verify.recipient': 'Recipient',
  'certificates.verify.course': 'Course',
  'certificates.verify.institution': 'Institution',
  'certificates.verify.completionDate': 'Completion date',
  'certificates.verify.issuedAt': 'Issue date',
  'certificates.verify.revokedAt': 'Date revoked',
  'certificates.verify.revokeReason': 'Reason for revoking',
  'certificates.verify.compare':
    'Compare these details with the document you received. A document with a different name or course is not genuine.',
  'certificates.verify.another': 'Check another code',
}
