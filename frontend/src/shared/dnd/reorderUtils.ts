/*
 * The order of items in one list or across several, as plain data. Nothing here
 * imports @dnd-kit: the same functions serve dragging, the move menus and the
 * optimistic cache updates, and run in node:test.
 *
 * Every function returns its input itself when nothing changes, so that
 * `before === after` tells a drop that moved something from one that did not.
 */

export interface Identified {
  readonly id: string
}

/** A list items can be moved into, such as a section or a layout column. */
export interface ItemContainer<T extends Identified> extends Identified {
  readonly items: readonly T[]
}

export interface ItemPlacement {
  readonly containerId: string
  readonly index: number
}

function clamp(index: number, max: number): number {
  return Math.max(0, Math.min(Math.trunc(index), max))
}

/** Moves the item at `from` to `to`; positions past the end mean the last one. */
export function reorderList<T>(items: readonly T[], from: number, to: number): readonly T[] {
  const moved = items[from]
  if (moved === undefined) {
    return items
  }
  const target = clamp(to, items.length - 1)
  if (target === from) {
    return items
  }
  const next = items.toSpliced(from, 1)
  next.splice(target, 0, moved)
  return next
}

export function indexOfItem(items: readonly Identified[], id: string): number {
  return items.findIndex((item) => item.id === id)
}

/** Where an item is, or null if no container holds it. */
export function findPlacement<T extends Identified>(
  containers: readonly ItemContainer<T>[],
  itemId: string,
): ItemPlacement | null {
  for (const container of containers) {
    const index = indexOfItem(container.items, itemId)
    if (index >= 0) {
      return { containerId: container.id, index }
    }
  }
  return null
}

/**
 * Puts an item at a position of a container, which may be the one it is in or
 * an empty one. The position counts the items without the moved one, as the
 * server does; past the end means last. Unknown items and containers change
 * nothing.
 */
export function moveItemBetweenContainers<T extends Identified>(
  containers: readonly ItemContainer<T>[],
  itemId: string,
  target: ItemPlacement,
): readonly ItemContainer<T>[] {
  const from = findPlacement(containers, itemId)
  const source = containers.find((container) => container.id === from?.containerId)
  const moved = from === null ? undefined : source?.items[from.index]
  if (from === null || moved === undefined || !containers.some(({ id }) => id === target.containerId)) {
    return containers
  }

  if (from.containerId === target.containerId) {
    const items = reorderList(source?.items ?? [], from.index, target.index)
    return items === source?.items
      ? containers
      : containers.map((container) => (container === source ? { ...container, items } : container))
  }

  return containers.map((container) => {
    if (container.id === from.containerId) {
      return { ...container, items: container.items.toSpliced(from.index, 1) }
    }
    if (container.id === target.containerId) {
      const index = clamp(target.index, container.items.length)
      return { ...container, items: container.items.toSpliced(index, 0, moved) }
    }
    return container
  })
}

const DROP_ZONE_PREFIX = 'drop-zone:'

/** The droppable id of a container itself, for one without items to aim for. */
export function dropZoneId(containerId: string): string {
  return `${DROP_ZONE_PREFIX}${containerId}`
}

/** The container a drop zone belongs to, or null for the id of an item. */
export function dropZoneContainer(id: string): string | null {
  return id.startsWith(DROP_ZONE_PREFIX) ? id.slice(DROP_ZONE_PREFIX.length) : null
}

/**
 * What an item dropped on `overId` does: on another item it takes that item's
 * place, on the drop zone of a container it goes last. `after` puts it behind
 * the other item instead.
 */
export function dropItemOver<T extends Identified>(
  containers: readonly ItemContainer<T>[],
  itemId: string,
  overId: string,
  after = false,
): readonly ItemContainer<T>[] {
  const zone = dropZoneContainer(overId)
  if (zone !== null) {
    return moveItemBetweenContainers(containers, itemId, { containerId: zone, index: Infinity })
  }
  const target = findPlacement(containers, overId)
  if (target === null) {
    return containers
  }
  return moveItemBetweenContainers(containers, itemId, {
    containerId: target.containerId,
    index: target.index + (after ? 1 : 0),
  })
}

/**
 * Where an item ended up, or null if that is where it started: then there is
 * nothing to save. This is what a move request needs.
 */
export function changedPlacement<T extends Identified>(
  before: readonly ItemContainer<T>[],
  after: readonly ItemContainer<T>[],
  itemId: string,
): ItemPlacement | null {
  const from = findPlacement(before, itemId)
  const to = findPlacement(after, itemId)
  if (from === null || to === null) {
    return null
  }
  return from.containerId === to.containerId && from.index === to.index ? null : to
}

/**
 * The ids in their new order, or null if the order is the same. This is what a
 * request that lists the whole order needs.
 */
export function changedOrder(
  before: readonly Identified[],
  after: readonly Identified[],
): readonly string[] | null {
  const same =
    before.length === after.length && before.every((item, index) => item.id === after[index]?.id)
  return same ? null : after.map((item) => item.id)
}
