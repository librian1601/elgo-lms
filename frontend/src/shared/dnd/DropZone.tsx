import type { ReactNode, Ref } from 'react'
import { cn } from '../../components/ui/cn.ts'

export interface DropZoneProps {
  readonly ref?: Ref<HTMLDivElement>
  /** An item that can be dropped here is being dragged. */
  readonly ready: boolean
  readonly isOver: boolean
  readonly children: ReactNode
}

/** The place to drop into a list that has no items to aim for. */
export function DropZone({ ref, ready, isOver, children }: DropZoneProps) {
  return (
    <div
      ref={ref}
      data-drop-zone=""
      className={cn(
        'flex min-h-14 items-center justify-center rounded-sm border border-dashed px-4 py-3 text-center text-sm transition-colors',
        isOver
          ? 'border-primary bg-accent-soft text-accent-foreground'
          : ready
            ? 'border-accent text-foreground'
            : 'border-border text-text-muted',
      )}
    >
      {children}
    </div>
  )
}
