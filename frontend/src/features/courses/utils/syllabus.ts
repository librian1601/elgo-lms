import { moveItemBetweenContainers } from '../../../shared/dnd/reorderUtils.ts'
import type { ItemContainer } from '../../../shared/dnd/reorderUtils.ts'
import type { Activity, ActivityList, MoveActivityRequest } from '../../activities/types.ts'
import type { CourseDetail, Section } from '../types.ts'

/** A section by id, with its activities in order. */
export type SyllabusSection = ItemContainer<Activity>

/** An activity on its way to a position of a section, maybe its own. */
export interface ActivityMove {
  readonly activityId: string
  readonly sectionId: string
  readonly position: number
}

function groupBySection(activities: readonly Activity[]): Map<string, Activity[]> {
  const groups = new Map<string, Activity[]>()
  for (const activity of activities.toSorted((a, b) => a.position - b.position)) {
    const group = groups.get(activity.section_id)
    if (group === undefined) {
      groups.set(activity.section_id, [activity])
    } else {
      group.push(activity)
    }
  }
  return groups
}

/** The sections in the order given, empty ones included. */
export function syllabusSections(
  sections: readonly Section[],
  activities: readonly Activity[],
): readonly SyllabusSection[] {
  const groups = groupBySection(activities)
  return sections.map(({ id }) => ({ id, items: groups.get(id) ?? [] }))
}

/** The course as it is once its sections are in the order of `sectionIds`. */
export function applySectionOrder(
  course: CourseDetail,
  sectionIds: readonly string[],
): CourseDetail {
  const rank = new Map(sectionIds.map((id, index) => [id, index]))
  // Sections the order does not know, added meanwhile, go last.
  const rankOf = (section: Section) => rank.get(section.id) ?? sectionIds.length + section.position
  return {
    ...course,
    sections: course.sections
      .toSorted((a, b) => rankOf(a) - rankOf(b))
      .map((section, position) => ({ ...section, position })),
  }
}

/** The activities as they are once one of them was moved. */
export function applyActivityMove(
  list: ActivityList,
  { activityId, sectionId, position }: ActivityMove,
): ActivityList {
  const groups = groupBySection(list.items)
  if (!groups.has(sectionId)) {
    groups.set(sectionId, [])
  }
  const before: readonly SyllabusSection[] = [...groups].map(([id, items]) => ({ id, items }))
  const after = moveItemBetweenContainers(before, activityId, {
    containerId: sectionId,
    index: position,
  })
  if (after === before) {
    return list
  }
  return {
    ...list,
    items: after.flatMap(({ id, items }) =>
      items.map((activity, index) =>
        activity.section_id === id && activity.position === index
          ? activity
          : { ...activity, section_id: id, position: index },
      ),
    ),
  }
}

export function toMoveRequest({ sectionId, position }: ActivityMove): MoveActivityRequest {
  return { target_section_id: sectionId, target_position: position }
}
