import { cn } from '../../../components/ui/index.ts'
import type { CompletionView } from '../../activities/components/ActivityRow.tsx'
import { SectionActivities } from '../../activities/components/SectionActivities.tsx'
import type { Section } from '../types.ts'
import type { SyllabusSection } from '../utils/syllabus.ts'
import { AddActivityButton } from './AddActivityButton.tsx'
import { SectionCard } from './SectionCard.tsx'

export interface SyllabusViewProps {
  readonly courseId: string
  /** In position order. */
  readonly sections: readonly Section[]
  /** Their activities, or undefined while those are not known. */
  readonly contents: readonly SyllabusSection[] | undefined
  readonly collapsedIds: ReadonlySet<string>
  readonly onToggleSection: (sectionId: string) => void
  readonly completion: CompletionView
}

export interface SyllabusReaderProps extends SyllabusViewProps {
  /** Offers to add activities, as the editor does whose place this keeps. */
  readonly onAddActivity?: (section: Section) => void
}

/** The syllabus to read. It brings no code for dragging. */
export function SyllabusReader({
  courseId,
  sections,
  contents,
  collapsedIds,
  onToggleSection,
  completion,
  onAddActivity,
}: SyllabusReaderProps) {
  return (
    <ol className="space-y-4">
      {sections.map((section, index) => {
        const activities = contents?.find(({ id }) => id === section.id)?.items
        const expanded = !collapsedIds.has(section.id)
        return (
          <SectionCard
            key={section.id}
            section={section}
            index={index}
            activityCount={activities?.length}
            expanded={expanded}
            onToggle={() => onToggleSection(section.id)}
          >
            {activities !== undefined && (
              <div
                className={cn(
                  'grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none',
                  expanded ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0',
                )}
              >
                <div className="overflow-hidden">
                  <div className="space-y-2 border-t border-border px-5 py-3 sm:ps-14">
                    <SectionActivities
                      courseId={courseId}
                      sectionTitle={section.title}
                      activities={activities}
                      completion={completion}
                    />
                    {onAddActivity !== undefined && (
                      <AddActivityButton
                        section={section}
                        divided={activities.length > 0}
                        onAdd={() => onAddActivity(section)}
                      />
                    )}
                  </div>
                </div>
              </div>
            )}
          </SectionCard>
        )
      })}
    </ol>
  )
}
