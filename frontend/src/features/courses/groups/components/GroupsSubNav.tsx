import { ArrowRight, Users } from 'lucide-react'
import { Link } from 'react-router'
import { buttonClassName, cn } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../../core/plugins/index.ts'
import { useCourseGroupsQuery } from '../hooks.ts'
import { groupsRoute } from '../routes.ts'

export interface GroupsSubNavProps {
  readonly courseId: string
  /** Managers see the participant list here; learners only their groups. */
  readonly showParticipants: boolean
}

/** The second level of the Participants tab: the list, and the groups. */
export function GroupsSubNav({ courseId, showParticipants }: GroupsSubNavProps) {
  const { t } = useI18n()
  const itemClass = 'shrink-0 rounded-sm px-3 py-1.5 text-sm font-medium transition-colors'
  return (
    <nav
      aria-label={t('groups.subNavAria')}
      className="flex flex-wrap items-center gap-1 rounded-md border border-border bg-surface-muted p-1"
    >
      <span
        aria-current="page"
        className={cn(itemClass, 'bg-surface text-foreground shadow-card')}
      >
        {showParticipants ? t('groups.subNavParticipants') : t('groups.subNavMyGroups')}
      </span>
      <Link
        to={groupsRoute(courseId)}
        className={cn(itemClass, 'text-text-muted hover:text-foreground')}
      >
        {t('groups.title')}
      </Link>
      <ExtensionSlot name="course.participants.subnav" context={{ courseId }} className="contents" />
    </nav>
  )
}

/** For learners in a course with groups: the groups they belong to. */
export function LearnerGroupsPanel({ courseId }: { readonly courseId: string }) {
  const { t, formatNumber } = useI18n()
  const query = useCourseGroupsQuery(courseId)
  const mine = (query.data?.items ?? []).filter((group) => group.is_member)

  return (
    <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="flex items-center gap-2 font-display text-lg font-medium text-foreground">
            <Users className="h-4 w-4 text-text-muted" aria-hidden="true" />
            {t('groups.myGroups')}
          </h2>
          <p className="max-w-prose text-xs text-text-muted">
            {query.data?.group_mode === 'visible'
              ? t('groups.mode.visibleHint')
              : t('groups.mode.separateHint')}
          </p>
        </div>
        <Link to={groupsRoute(courseId)} className={buttonClassName('secondary', 'sm')}>
          <span>{t('groups.openPage')}</span>
          <ArrowRight className="h-3.5 w-3.5 rtl:rotate-180" aria-hidden="true" />
        </Link>
      </div>
      {query.isPending ? (
        <p aria-live="polite" className="text-sm text-text-muted">
          {t('groups.loading')}
        </p>
      ) : query.isError ? (
        <p className="text-sm text-text-muted">{t('groups.loadError')}</p>
      ) : mine.length === 0 ? (
        <p className="text-sm text-text-muted">{t('groups.emptyLearner')}</p>
      ) : (
        <ul className="divide-y divide-border border-y border-border">
          {mine.map((group) => (
            <li key={group.id} className="flex items-center justify-between gap-3 py-2.5 text-sm">
              <span className="truncate font-medium text-foreground">{group.name}</span>
              <span className="shrink-0 text-xs text-text-muted tabular-nums">
                {t('groups.memberCount', { count: formatNumber(group.member_count) })}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
