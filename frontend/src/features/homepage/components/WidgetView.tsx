import type { HomepageStats, HomepageWidget } from '../types.ts'
import { AcademicAgenda } from '../widgets/AcademicAgenda.tsx'
import { CtaBanner } from '../widgets/CtaBanner.tsx'
import { FaqAccordion } from '../widgets/FaqAccordion.tsx'
import { FeatureCards } from '../widgets/FeatureCards.tsx'
import { FeaturedCourses } from '../widgets/FeaturedCourses.tsx'
import { HeroBanner } from '../widgets/HeroBanner.tsx'
import { InstitutionStats } from '../widgets/InstitutionStats.tsx'
import { PortalAnnouncements } from '../widgets/PortalAnnouncements.tsx'
import { RichTextMedia } from '../widgets/RichTextMedia.tsx'
import { SpacerDivider } from '../widgets/SpacerDivider.tsx'
import { VideoEmbed } from '../widgets/VideoEmbed.tsx'

export interface WidgetViewProps {
  readonly widget: HomepageWidget
  readonly stats: HomepageStats | undefined
  /** The heading of the first banner is that of the page. */
  readonly isPageHeading?: boolean
  /** Shown in the builder. */
  readonly isPreview?: boolean
}

/** Shows a widget as visitors see it. A type this version does not know shows nothing. */
export function WidgetView({
  widget,
  stats,
  isPageHeading = false,
  isPreview = false,
}: WidgetViewProps) {
  switch (widget.type) {
    case 'hero_banner':
      return (
        <HeroBanner props={widget.props} isPageHeading={isPageHeading} isPreview={isPreview} />
      )
    case 'featured_courses':
      return <FeaturedCourses props={widget.props} />
    case 'portal_announcements':
      return <PortalAnnouncements props={widget.props} />
    case 'academic_agenda_term':
      return <AcademicAgenda props={widget.props} />
    case 'institution_stats':
      return <InstitutionStats props={widget.props} stats={stats} />
    case 'rich_text_media':
      return <RichTextMedia props={widget.props} />
    case 'feature_cards':
      return <FeatureCards props={widget.props} />
    case 'cta_banner':
      return <CtaBanner props={widget.props} />
    case 'faq_accordion':
      return <FaqAccordion props={widget.props} />
    case 'safe_video_embed':
      return <VideoEmbed props={widget.props} />
    case 'spacer_divider':
      return <SpacerDivider props={widget.props} />
    default:
      return null
  }
}
