import {
  CalendarDays,
  ChartNoAxesColumn,
  CircleQuestionMark,
  Clapperboard,
  FileText,
  GalleryHorizontalEnd,
  GraduationCap,
  LayoutGrid,
  Megaphone,
  MousePointerClick,
  SeparatorHorizontal,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import type { I18nContextValue } from '../../../core/i18n/index.ts'
import type { HomepageStats, HomepageWidget, WidgetProps, WidgetType } from '../types.ts'
import { mediaSource, videoEmbedUrl } from '../utils/links.ts'
import { createWidgetId } from './layoutEdits.ts'

type Translate = I18nContextValue['t']

/** The most entries of a widget with a list, as on the server. */
export const MAX_FEATURE_CARDS = 6
export const MAX_QUESTIONS = 12

/** Widgets with live data of the portal, and those with content of one's own. */
export const LIVE_WIDGETS = [
  'hero_banner',
  'featured_courses',
  'portal_announcements',
  'academic_agenda_term',
  'institution_stats',
] as const satisfies readonly WidgetType[]

export const CUSTOM_WIDGETS = [
  'rich_text_media',
  'feature_cards',
  'cta_banner',
  'faq_accordion',
  'safe_video_embed',
  'spacer_divider',
] as const satisfies readonly WidgetType[]

export const WIDGET_ICONS: Readonly<Record<WidgetType, LucideIcon>> = {
  hero_banner: GalleryHorizontalEnd,
  featured_courses: GraduationCap,
  portal_announcements: Megaphone,
  academic_agenda_term: CalendarDays,
  institution_stats: ChartNoAxesColumn,
  rich_text_media: FileText,
  feature_cards: LayoutGrid,
  cta_banner: MousePointerClick,
  faq_accordion: CircleQuestionMark,
  safe_video_embed: Clapperboard,
  spacer_divider: SeparatorHorizontal,
}

export const EMPTY_FEATURE: WidgetProps<'feature_cards'>['items'][number] = {
  icon: 'book-open',
  title: '',
  description: '',
  href: '',
}

export const EMPTY_QUESTION: WidgetProps<'faq_accordion'>['items'][number] = {
  question: '',
  answer: '',
}

/**
 * A new widget. Those with live data start with the texts of the built-in home
 * page; the others start empty, as only the administrator knows their content.
 */
export function createWidget(type: WidgetType, t: Translate): HomepageWidget {
  const base = { id: createWidgetId(), hidden: false }
  switch (type) {
    case 'hero_banner':
      return {
        ...base,
        type,
        props: {
          eyebrow: '',
          title: t('home.heroTitle'),
          subtitle: t('home.heroSubtitle'),
          primary_cta_label: t('home.signIn'),
          primary_cta_href: '/login',
          secondary_cta_label: t('home.browseCatalog'),
          secondary_cta_href: '/courses',
          alignment: 'split',
          show_search: false,
          media_url: '',
        },
      }
    case 'featured_courses':
      return {
        ...base,
        type,
        props: {
          title: t('catalog.publicTitle'),
          subtitle: t('catalog.publicSubtitle'),
          limit: 6,
          show_category_filter: false,
          empty_text: t('catalog.emptyPublic'),
        },
      }
    case 'portal_announcements':
      return {
        ...base,
        type,
        props: { title: t('home.announcementsTitle'), limit: 5, show_excerpt: true },
      }
    case 'academic_agenda_term':
      return {
        ...base,
        type,
        props: {
          title: t('home.agendaTitle'),
          show_term_banner: true,
          show_upcoming_agenda: true,
          agenda_limit: 6,
        },
      }
    case 'institution_stats':
      return {
        ...base,
        type,
        props: {
          title: '',
          show_courses: true,
          show_students: true,
          show_instructors: true,
          show_categories: true,
        },
      }
    case 'rich_text_media':
      return {
        ...base,
        type,
        props: { title: '', body_html: '', media_url: '', media_alt: '', media_position: 'left' },
      }
    case 'feature_cards':
      return {
        ...base,
        type,
        props: { title: '', subtitle: '', columns: 3, items: [EMPTY_FEATURE] },
      }
    case 'cta_banner':
      return {
        ...base,
        type,
        props: { title: '', description: '', button_label: '', button_href: '', variant: 'primary' },
      }
    case 'faq_accordion':
      return { ...base, type, props: { title: '', items: [EMPTY_QUESTION] } }
    case 'safe_video_embed':
      return { ...base, type, props: { title: '', caption: '', embed_url: '' } }
    case 'spacer_divider':
      return { ...base, type, props: { height: 'md', show_divider: true } }
  }
}

/** What a widget is called: its type and, if it has one, its own title. */
export function widgetName(widget: HomepageWidget, t: Translate): string {
  const title = 'title' in widget.props ? widget.props.title.trim() : ''
  const type = t(`homepage.widget.${widget.type}`)
  return title === '' ? type : `${type}: ${title}`
}

/** The page would show nothing of this widget, so the canvas says what to do. */
export function isWidgetBlank(widget: HomepageWidget, stats: HomepageStats): boolean {
  switch (widget.type) {
    case 'hero_banner':
      return widget.props.title === '' && widget.props.subtitle === ''
    case 'institution_stats': {
      const { show_courses, show_students, show_instructors, show_categories } = widget.props
      return (
        Object.keys(stats).length === 0 ||
        !(show_courses || show_students || show_instructors || show_categories)
      )
    }
    case 'academic_agenda_term':
      return !widget.props.show_term_banner && !widget.props.show_upcoming_agenda
    case 'rich_text_media':
      return (
        widget.props.title === '' &&
        widget.props.body_html === '' &&
        (widget.props.media_position === 'none' || mediaSource(widget.props.media_url, '') === null)
      )
    case 'feature_cards':
      return (
        widget.props.title === '' &&
        widget.props.items.every((item) => item.title === '' && item.description === '')
      )
    case 'cta_banner':
      return widget.props.title === '' && widget.props.description === ''
    case 'faq_accordion':
      return widget.props.title === '' && widget.props.items.every((item) => item.question === '')
    case 'safe_video_embed':
      return videoEmbedUrl(widget.props.embed_url) === null
    default:
      return false
  }
}
