import {
  Award,
  BookOpen,
  CalendarDays,
  ChartNoAxesColumn,
  ClipboardList,
  Globe,
  GraduationCap,
  Library,
  MessageSquare,
  Monitor,
  ShieldCheck,
  Timer,
  Users,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import type { HomepageFeatureIcon } from '../types.ts'

interface FeatureIcon {
  readonly icon: LucideIcon
  readonly tintClass: string
}

const PLAIN_TINT = 'bg-accent-soft text-accent-foreground'

/** The icons a feature card can have. Those of an activity keep its tint. */
export const FEATURE_ICONS: Readonly<Record<HomepageFeatureIcon, FeatureIcon>> = {
  award: { icon: Award, tintClass: 'bg-activity-resource-bg text-activity-resource-fg' },
  'book-open': { icon: BookOpen, tintClass: 'bg-activity-page-bg text-activity-page-fg' },
  calendar: { icon: CalendarDays, tintClass: PLAIN_TINT },
  chart: { icon: ChartNoAxesColumn, tintClass: PLAIN_TINT },
  'clipboard-list': {
    icon: ClipboardList,
    tintClass: 'bg-activity-assignment-bg text-activity-assignment-fg',
  },
  globe: { icon: Globe, tintClass: PLAIN_TINT },
  'graduation-cap': { icon: GraduationCap, tintClass: PLAIN_TINT },
  library: { icon: Library, tintClass: PLAIN_TINT },
  message: { icon: MessageSquare, tintClass: PLAIN_TINT },
  monitor: { icon: Monitor, tintClass: PLAIN_TINT },
  shield: { icon: ShieldCheck, tintClass: PLAIN_TINT },
  timer: { icon: Timer, tintClass: 'bg-activity-quiz-bg text-activity-quiz-fg' },
  users: { icon: Users, tintClass: PLAIN_TINT },
}
