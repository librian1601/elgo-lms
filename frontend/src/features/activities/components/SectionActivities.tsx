import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useManualCompletion } from '../hooks/useManualCompletion.ts'
import type { Activity } from '../types.ts'
import { ActivityRow } from './ActivityRow.tsx'
import type { CompletionView } from './ActivityRow.tsx'

export interface SectionActivitiesProps {
  readonly courseId: string
  readonly sectionTitle: string
  /** In position order. */
  readonly activities: readonly Activity[]
  readonly completion: CompletionView
}

/** The activities of one section, to read and open. */
export function SectionActivities({
  courseId,
  sectionTitle,
  activities,
  completion,
}: SectionActivitiesProps) {
  const { t } = useI18n()
  const manual = useManualCompletion(courseId)

  return (
    <div className="space-y-2">
      {manual.error !== null && <ErrorNotice message={manual.error} />}
      {activities.length > 0 && (
        <ul
          aria-label={t('activity.listAria', { section: sectionTitle })}
          className="divide-y divide-border"
        >
          {activities.map((activity) => (
            <ActivityRow
              key={activity.id}
              activity={activity}
              completion={completion}
              manual={manual}
            />
          ))}
        </ul>
      )}
    </div>
  )
}
