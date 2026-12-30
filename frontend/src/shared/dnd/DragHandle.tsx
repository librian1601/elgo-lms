import type { DraggableAttributes, DraggableSyntheticListeners } from '@dnd-kit/core'
import { GripVertical } from 'lucide-react'
import type { Ref } from 'react'
import { cn } from '../../components/ui/cn.ts'

export interface DragHandleProps {
  /** Names the item, such as "Geser Minggu 1". */
  readonly label: string
  readonly ref?: Ref<HTMLButtonElement>
  readonly attributes: DraggableAttributes
  readonly listeners: DraggableSyntheticListeners
  readonly className?: string
}

/**
 * The only part of an item that starts a drag, so that its links, buttons and
 * text keep working. It is a button: Space or Enter picks the item up.
 */
export function DragHandle({ label, ref, attributes, listeners, className }: DragHandleProps) {
  return (
    <button
      ref={ref}
      type="button"
      data-drag-handle=""
      {...attributes}
      {...listeners}
      aria-label={label}
      className={cn(
        'inline-flex h-8 w-7 shrink-0 cursor-grab touch-manipulation items-center justify-center rounded-sm text-text-muted transition-colors select-none',
        'hover:bg-surface-muted hover:text-foreground active:cursor-grabbing',
        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
        className,
      )}
    >
      <GripVertical className="h-4 w-4" aria-hidden="true" />
    </button>
  )
}
