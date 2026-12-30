import { pointerWithin } from '@dnd-kit/core'
import type { ClientRect, CollisionDetection, DroppableContainer } from '@dnd-kit/core'
import { hasSortableData } from '@dnd-kit/sortable'
import { dropZoneContainer } from './reorderUtils.ts'

/**
 * What a dragged item is over, in vertical lists whose items differ in height.
 *
 * With a pointer it is what lies under it. The keyboard, and a pointer between
 * two items, take the item whose top or bottom edge is nearest: keyboard moves
 * align the dragged item with one of the two. Distances between centers would
 * skip past tall items.
 */
export const pointerOrNearestEdge: CollisionDetection = (args) => {
  const underPointer = pointerWithin(args)
  if (underPointer.length > 0) {
    return underPointer
  }
  const { collisionRect, droppableContainers, droppableRects } = args
  return droppableContainers
    .flatMap((droppableContainer) => {
      const rect = droppableRects.get(droppableContainer.id)
      if (rect === undefined) {
        return []
      }
      const value = Math.min(
        Math.abs(rect.top - collisionRect.top),
        Math.abs(rect.bottom - collisionRect.bottom),
      )
      return [{ id: droppableContainer.id, data: { droppableContainer, value } }]
    })
    .toSorted((a, b) => a.data.value - b.data.value)
}

function containerOf(droppable: DroppableContainer): string | null {
  // hasSortableData asks for anything with data, which a droppable has.
  return hasSortableData(droppable) ? String(droppable.data.current.sortable.containerId) : null
}

/**
 * What a dragged item is over, in vertical lists that stand side by side, such
 * as the columns of a page. Each list is a SortableContext named like the
 * container of its drop zone, and the zone covers the whole list.
 *
 * With a pointer it is the item under it, else the nearest one of the list
 * around it. Below the last item of another list, and in an empty one, it is
 * the zone, which appends. The keyboard takes the nearest item or empty list,
 * sideways as well.
 */
export const pointerOrNearestInColumn: CollisionDetection = (args) => {
  const { active, collisionRect, droppableContainers, droppableRects, pointerCoordinates } = args
  const itemsOf = (containerId: string) =>
    droppableContainers.filter((droppable) => containerOf(droppable) === containerId)
  const nearest = (
    candidates: readonly DroppableContainer[],
    distance: (rect: ClientRect) => number,
  ) =>
    candidates
      .flatMap((droppableContainer) => {
        const rect = droppableRects.get(droppableContainer.id)
        return rect === undefined
          ? []
          : [
              {
                id: droppableContainer.id,
                data: { droppableContainer, value: distance(rect) },
              },
            ]
      })
      .toSorted((a, b) => a.data.value - b.data.value)

  if (pointerCoordinates !== null) {
    const under = pointerWithin(args)
    const items = under.filter(({ id }) => dropZoneContainer(String(id)) === null)
    if (items.length > 0) {
      return items
    }
    const zone = under[0]
    if (zone !== undefined) {
      const { y } = pointerCoordinates
      const inList = itemsOf(dropZoneContainer(String(zone.id)) ?? '')
      const appends = inList.every(
        ({ id }) => id !== active.id && y > (droppableRects.get(id)?.bottom ?? 0),
      )
      return appends
        ? [zone]
        : nearest(inList, (rect) => Math.min(Math.abs(rect.top - y), Math.abs(rect.bottom - y)))
    }
  }
  return nearest(
    droppableContainers.filter(({ id }) => {
      const zone = dropZoneContainer(String(id))
      return zone === null || itemsOf(zone).length === 0
    }),
    (rect) =>
      Math.min(
        Math.abs(rect.top - collisionRect.top),
        Math.abs(rect.bottom - collisionRect.bottom),
      ) + Math.abs(rect.left - collisionRect.left),
  )
}
