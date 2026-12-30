import { cn } from '../../components/ui/cn.ts'

/**
 * Marks where the dragged item will land. It covers the item left behind in
 * the list, which therefore has to be positioned (`relative`).
 */
export function DropIndicator({ className }: { readonly className?: string }) {
  return (
    <span
      aria-hidden="true"
      data-drop-indicator=""
      className={cn(
        'pointer-events-none absolute inset-0 rounded-sm border border-dashed border-primary bg-accent-soft/50',
        className,
      )}
    />
  )
}
