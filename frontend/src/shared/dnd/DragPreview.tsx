import { GripVertical } from 'lucide-react'
import type { ReactNode } from 'react'

export interface DragPreviewProps {
  readonly icon?: ReactNode
  readonly title: string
}

/** What follows the pointer: the title only, however tall the item is. */
export function DragPreview({ icon, title }: DragPreviewProps) {
  return (
    <div className="flex w-fit max-w-full cursor-grabbing items-center gap-3 rounded-md border border-border bg-surface px-3 py-2.5 shadow-popover">
      <GripVertical className="h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
      {icon}
      <span className="min-w-0 truncate text-sm font-medium text-foreground">{title}</span>
    </div>
  )
}
