import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { WidgetHeader } from '../components/WidgetHeader.tsx'
import type { HomepageStats, WidgetProps } from '../types.ts'

const COUNTS = [
  { shown: 'show_courses', count: 'courses', labelKey: 'homepage.stats.courses' },
  { shown: 'show_students', count: 'students', labelKey: 'homepage.stats.students' },
  { shown: 'show_instructors', count: 'instructors', labelKey: 'homepage.stats.instructors' },
  { shown: 'show_categories', count: 'categories', labelKey: 'homepage.stats.categories' },
] as const satisfies readonly {
  readonly shown: keyof WidgetProps<'institution_stats'>
  readonly count: keyof HomepageStats
  readonly labelKey: TranslationKey
}[]

export interface InstitutionStatsProps {
  readonly props: WidgetProps<'institution_stats'>
  /** A count the server could not make is missing, and so is its place. */
  readonly stats: HomepageStats | undefined
}

export function InstitutionStats({ props, stats }: InstitutionStatsProps) {
  const { t, formatNumber } = useI18n()
  const entries = COUNTS.flatMap(({ shown, count, labelKey }) => {
    const value = stats?.[count]
    return props[shown] && value !== undefined ? [{ labelKey, value }] : []
  })
  if (entries.length === 0) {
    return null
  }
  return (
    <div className="space-y-6">
      <WidgetHeader title={props.title} />
      <dl className="flex flex-wrap gap-x-12 gap-y-6">
        {entries.map(({ labelKey, value }) => (
          <div key={labelKey} className="flex flex-col-reverse border-s-2 border-accent ps-4">
            <dt className="text-sm text-text-muted">{t(labelKey)}</dt>
            <dd className="font-display text-3xl font-medium tabular-nums text-foreground">
              {formatNumber(value)}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  )
}
