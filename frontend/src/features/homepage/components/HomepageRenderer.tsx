import { useTheme } from '../../../core/theme/index.ts'
import type { HomepageLayout, HomepageStats } from '../types.ts'
import { SectionFrame } from './SectionFrame.tsx'
import { WidgetView } from './WidgetView.tsx'

export interface HomepageRendererProps {
  readonly layout: HomepageLayout
  readonly stats: HomepageStats | undefined
}

/**
 * The home page of a published layout. It is part of the public page, so it
 * must not import anything of the builder or of @dnd-kit.
 */
export function HomepageRenderer({ layout, stats }: HomepageRendererProps) {
  const { theme } = useTheme()
  const sections = layout.sections.filter((section) => !section.hidden)
  const firstBanner = sections
    .flatMap((section) => section.columns.flatMap((column) => column.widgets))
    .find((widget) => widget.type === 'hero_banner' && !widget.hidden)

  return (
    <div className="@container/page">
      {firstBanner === undefined && (
        <h1 className="sr-only">{theme.institution_name.trim() || 'elgo-lms'}</h1>
      )}
      {sections.map((section, index) => (
        <section key={section.id} id={section.id} className="scroll-mt-16">
          <SectionFrame
            section={section}
            divided={index > 0}
            renderColumn={(column) => (
              <div className="space-y-10">
                {section.columns[column]?.widgets
                  .filter((widget) => !widget.hidden)
                  .map((widget) => (
                    <WidgetView
                      key={widget.id}
                      widget={widget}
                      stats={stats}
                      isPageHeading={widget.id === firstBanner?.id}
                    />
                  ))}
              </div>
            )}
          />
        </section>
      ))}
    </div>
  )
}
