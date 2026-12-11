import { useI18n } from '../../../core/i18n/index.ts'
import { StudentGradebook } from './StudentGradebook.tsx'
import { TeacherGradebook } from './TeacherGradebook.tsx'

export interface GradebookPanelProps {
  readonly courseId: string
  readonly courseCode: string
  /** gradebook:view_all: the whole class. Otherwise the viewer's own grades. */
  readonly canViewAll: boolean
  readonly canEdit: boolean
}

/** The course's Grades tab. The server decides again on every request. */
export function GradebookPanel({ courseId, courseCode, canViewAll, canEdit }: GradebookPanelProps) {
  const { t } = useI18n()
  return (
    <section aria-labelledby="gradebook-heading" className="space-y-6">
      <h2 id="gradebook-heading" className="sr-only">
        {t('gradebook.heading')}
      </h2>
      {canViewAll ? (
        <TeacherGradebook courseId={courseId} courseCode={courseCode} canEdit={canEdit} />
      ) : (
        <StudentGradebook courseId={courseId} />
      )}
    </section>
  )
}
