import { pointerWithin } from '@dnd-kit/core'
import type { CollisionDetection } from '@dnd-kit/core'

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
