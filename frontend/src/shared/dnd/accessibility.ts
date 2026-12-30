import type { DndContextProps, UniqueIdentifier } from '@dnd-kit/core'
import { useRef } from 'react'
import { useI18n } from '../../core/i18n/index.ts'
import type { I18nContextValue } from '../../core/i18n/index.ts'

type Translate = I18nContextValue['t']

/** An item and its place in a list, counted from 1 as it is read out. */
export interface SpokenItem {
  readonly title: string
  readonly position: number
  readonly total: number
  /** The title of the list, if there is more than one. */
  readonly container?: string
}

function spokenPlace(t: Translate, { position, total, container }: SpokenItem): string {
  return container === undefined
    ? t('dnd.place', { position, total })
    : t('dnd.placeIn', { position, total, container })
}

function say(
  t: Translate,
  key: 'dnd.pickedUp' | 'dnd.moved' | 'dnd.dropped' | 'dnd.cancelled',
  item: SpokenItem,
): string {
  return t(key, { title: item.title, place: spokenPlace(t, item) })
}

/** What is read out after a move, also one made without dragging. */
export function describeDrop(t: Translate, item: SpokenItem): string {
  return say(t, 'dnd.dropped', item)
}

/**
 * Localized instructions and announcements for screen readers, for the
 * `accessibility` of a DndContext.
 *
 * `describe` tells where the dragged item would land on `overId`, or where it
 * is now if that is null. The handlers of the DndContext have run by then: at
 * the end of a drag the item is already in its new place, or back in its old.
 */
export function useDndAccessibility(
  describe: (activeId: UniqueIdentifier, overId: UniqueIdentifier | null) => SpokenItem | null,
): NonNullable<DndContextProps['accessibility']> {
  const { t } = useI18n()
  // A drag begins over the item itself. Reading out that it is where it was
  // picked up would cut off that it was picked up.
  const lastPlace = useRef('')
  const announce = (
    key: Parameters<typeof say>[1],
    activeId: UniqueIdentifier,
    overId: UniqueIdentifier | null = null,
  ): string | undefined => {
    const item = describe(activeId, overId)
    if (item === null) {
      return undefined
    }
    const place = spokenPlace(t, item)
    if (key === 'dnd.moved' && place === lastPlace.current) {
      return undefined
    }
    lastPlace.current = place
    return say(t, key, item)
  }
  return {
    screenReaderInstructions: { draggable: t('dnd.instructions') },
    announcements: {
      onDragStart: ({ active }) => announce('dnd.pickedUp', active.id),
      onDragOver: ({ active, over }) => announce('dnd.moved', active.id, over?.id),
      onDragEnd: ({ active }) => announce('dnd.dropped', active.id),
      onDragCancel: ({ active }) => announce('dnd.cancelled', active.id),
    },
  }
}
