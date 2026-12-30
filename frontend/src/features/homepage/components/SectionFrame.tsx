import type { ReactNode } from 'react'
import { cn } from '../../../components/ui/index.ts'
import type { HomepageSection, SectionLayout, SectionSurface } from '../types.ts'

const SURFACE_CLASSES: Readonly<Record<SectionSurface, string>> = {
  default: 'bg-bg',
  subtle: 'bg-surface-muted',
  accent: 'bg-accent-soft',
}

const GRID_CLASSES: Readonly<Record<SectionLayout, string>> = {
  '1-col': '',
  '2-col-50-50': '@2xl/page:grid-cols-2',
  '2-col-66-33': '@2xl/page:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]',
  '3-col': '@3xl/page:grid-cols-3',
}

export interface SectionFrameProps {
  readonly section: HomepageSection
  /** Sets the section off from the one above it. */
  readonly divided: boolean
  readonly renderColumn: (columnIndex: number) => ReactNode
}

/**
 * A section and its columns, on the page and in the builder. Widths are those of
 * the page (`@container/page`) and of the column, not of the window, so that the
 * narrow preview of the builder looks like a phone.
 */
export function SectionFrame({ section, divided, renderColumn }: SectionFrameProps) {
  return (
    <div
      className={cn(SURFACE_CLASSES[section.surface], divided && 'border-t border-border')}
    >
      <div className="mx-auto w-full max-w-6xl px-5 py-10 @2xl/page:px-8 @2xl/page:py-14">
        <div className={cn('grid grid-cols-1 gap-8', GRID_CLASSES[section.layout])}>
          {section.columns.map((_, index) => (
            // Columns have no identity but their place.
            <div key={index} className="@container min-w-0">
              {renderColumn(index)}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
