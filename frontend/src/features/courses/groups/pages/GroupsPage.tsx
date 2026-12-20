import { Plus, Settings, Shuffle, Users } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { ApiError } from '../../../../api/types.ts'
import { useReturnToState } from '../../../../components/layout/formPageNavigation.ts'
import {
  Button,
  buttonClassName,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../../components/ui/index.ts'
import { SafeContent } from '../../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../../core/plugins/index.ts'
import { ConfirmDialog } from '../../components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../components/Feedback.tsx'
import { useCourseQuery } from '../../hooks/useCourseQueries.ts'
import { toFormError } from '../../utils/format.ts'
import { courseRoute, courseSettingsRoute } from '../../utils/routes.ts'
import { AutoAssignDialog } from '../components/AutoAssignDialog.tsx'
import { GroupsPageHeader } from '../components/GroupsPageHeader.tsx'
import { useCourseGroupMutations, useCourseGroupsQuery } from '../hooks.ts'
import { editGroupRoute, groupMembersRoute, newGroupRoute } from '../routes.ts'
import type { CourseGroup, CourseGroupMode } from '../types.ts'

function useGroupModeText(mode: CourseGroupMode) {
  const { t } = useI18n()
  switch (mode) {
    case 'separate':
      return { label: t('groups.mode.separate'), hint: t('groups.mode.separateHint') }
    case 'visible':
      return { label: t('groups.mode.visible'), hint: t('groups.mode.visibleHint') }
    default:
      return { label: t('groups.mode.none'), hint: t('groups.mode.noneHint') }
  }
}

function GroupModeStatus({
  courseId,
  mode,
  canManage,
}: {
  readonly courseId: string
  readonly mode: CourseGroupMode
  readonly canManage: boolean
}) {
  const { t } = useI18n()
  const text = useGroupModeText(mode)
  return (
    <section
      aria-label={t('groups.mode.title')}
      className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-border bg-surface px-4 py-3 shadow-card"
    >
      <div className="min-w-0 space-y-0.5">
        <p className="flex flex-wrap items-center gap-2 text-sm text-foreground">
          <span className="font-medium">{t('groups.mode.title')}</span>
          <StatusIndicator label={text.label} tone={mode === 'none' ? 'neutral' : 'success'} />
        </p>
        <p className="text-xs text-text-muted">{text.hint}</p>
      </div>
      {canManage && (
        <Link to={courseSettingsRoute(courseId)} className={buttonClassName('ghost', 'sm')}>
          <Settings className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('groups.mode.change')}</span>
        </Link>
      )}
    </section>
  )
}

interface GroupsTableProps {
  readonly courseId: string
  readonly groups: readonly CourseGroup[]
  readonly mode: CourseGroupMode
  readonly canManage: boolean
  readonly loading: boolean
  readonly onDelete: (group: CourseGroup) => void
}

function GroupsTable({ courseId, groups, mode, canManage, loading, onDelete }: GroupsTableProps) {
  const { t, formatNumber } = useI18n()
  const returnTo = useReturnToState()
  const columns = canManage ? 5 : 4

  return (
    <Table>
      <TableHead>
        <TableRow>
          <TableHeaderCell>{t('groups.colName')}</TableHeaderCell>
          {canManage && <TableHeaderCell>{t('groups.colIdNumber')}</TableHeaderCell>}
          <TableHeaderCell className="text-end">{t('groups.colMembers')}</TableHeaderCell>
          <TableHeaderCell>{t('groups.colDescription')}</TableHeaderCell>
          <TableHeaderCell className="text-end">{t('groups.colActions')}</TableHeaderCell>
        </TableRow>
      </TableHead>
      <TableBody>
        {loading ? (
          <TableEmpty colSpan={columns} message={t('groups.loading')} />
        ) : groups.length === 0 ? (
          <TableEmpty
            colSpan={columns}
            message={canManage ? t('groups.emptyManage') : t('groups.emptyLearner')}
          />
        ) : (
          groups.map((group) => {
            // Learners open another group only where groups are visible.
            const canOpen = canManage || group.is_member || mode === 'visible'
            return (
              <TableRow key={group.id}>
                <TableCell>
                  <span className="block max-w-64 min-w-36">
                    <span className="block truncate font-medium" title={group.name}>
                      {group.name}
                    </span>
                    {group.is_member && (
                      <span className="block text-xs text-text-muted">{t('groups.yourGroup')}</span>
                    )}
                  </span>
                </TableCell>
                {canManage && (
                  <TableCell mono className="text-xs whitespace-nowrap text-text-muted">
                    {group.id_number ?? '—'}
                  </TableCell>
                )}
                <TableCell className="text-end whitespace-nowrap tabular-nums">
                  {formatNumber(group.member_count)}
                </TableCell>
                <TableCell>
                  {group.description !== '' ? (
                    <SafeContent
                      content={group.description}
                      format="html"
                      className="line-clamp-2 max-w-md min-w-48 text-xs text-text-muted"
                    />
                  ) : (
                    <span className="text-xs text-text-muted">—</span>
                  )}
                </TableCell>
                <TableCell className="text-end whitespace-nowrap">
                  {canOpen && (
                    <Link
                      to={groupMembersRoute(courseId, group.id)}
                      state={returnTo}
                      aria-label={t('groups.membersAria', { name: group.name })}
                      className={buttonClassName('ghost', 'sm')}
                    >
                      {canManage ? t('groups.manageMembers') : t('groups.viewMembers')}
                    </Link>
                  )}
                  {canManage && (
                    <>
                      <Link
                        to={editGroupRoute(courseId, group.id)}
                        state={returnTo}
                        aria-label={t('groups.editAria', { name: group.name })}
                        className={buttonClassName('ghost', 'sm')}
                      >
                        {t('common.edit')}
                      </Link>
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        aria-label={t('groups.deleteAria', { name: group.name })}
                        onClick={() => onDelete(group)}
                      >
                        {t('common.delete')}
                      </Button>
                    </>
                  )}
                </TableCell>
              </TableRow>
            )
          })
        )}
      </TableBody>
    </Table>
  )
}

/** The groups of a course at /courses/:courseId/groups. */
export function GroupsPage() {
  const { t, locale, formatNumber } = useI18n()
  const { courseId = '' } = useParams()
  const returnTo = useReturnToState()
  const courseQuery = useCourseQuery(courseId)
  const groupsQuery = useCourseGroupsQuery(courseId)
  const { remove } = useCourseGroupMutations(courseId)
  const [deleting, setDeleting] = useState<CourseGroup | null>(null)
  const [autoAssigning, setAutoAssigning] = useState(false)
  const [feedback, setFeedback] = useState<string | null>(null)

  const listing = groupsQuery.data
  const canManage = listing?.can_manage ?? false
  const mode = listing?.group_mode ?? courseQuery.data?.group_mode ?? 'none'
  const groups = listing?.items ?? []
  const courseTitle = courseQuery.data?.title ?? t('groups.courseFallback')
  const backTo = courseRoute(courseId, 'participants')
  const forbidden = groupsQuery.error instanceof ApiError && groupsQuery.error.status === 403

  return (
    <div className="space-y-6">
      <GroupsPageHeader
        title={t('groups.title')}
        backTo={backTo}
        breadcrumbs={[
          { label: courseTitle, to: courseRoute(courseId) },
          { label: t('course.tabParticipants'), to: backTo },
          { label: t('groups.title') },
        ]}
        meta={
          listing !== undefined ? (
            <span className="tabular-nums">
              {t('groups.count', { count: formatNumber(groups.length) })}
            </span>
          ) : undefined
        }
        actions={
          canManage ? (
            <>
              <ExtensionSlot name="course.groups.actions" context={{ courseId }} />
              <Button onClick={() => setAutoAssigning(true)}>
                <Shuffle className="h-4 w-4" aria-hidden="true" />
                <span>{t('groups.autoAssign.open')}</span>
              </Button>
              <Link to={newGroupRoute(courseId)} state={returnTo} className={buttonClassName('primary')}>
                <Plus className="h-4 w-4" aria-hidden="true" />
                <span>{t('groups.create')}</span>
              </Link>
            </>
          ) : undefined
        }
      />

      {feedback !== null && (
        <div
          role="status"
          aria-live="polite"
          className="rounded-sm border border-success bg-success-soft px-4 py-2.5 text-sm text-success-foreground"
        >
          {feedback}
        </div>
      )}

      {forbidden ? (
        <section className="space-y-2 rounded-md border border-border bg-surface p-6 shadow-card">
          <h2 className="font-display text-lg font-medium text-foreground">
            {t('formPage.forbiddenTitle')}
          </h2>
          <p className="max-w-prose text-sm text-text-muted">{t('groups.forbiddenBody')}</p>
        </section>
      ) : (
        <>
          {groupsQuery.isError && (
            <ErrorNotice
              message={toFormError(groupsQuery.error, undefined, undefined, locale).message}
              onRetry={() => void groupsQuery.refetch()}
            />
          )}
          {listing !== undefined && (
            <GroupModeStatus courseId={courseId} mode={mode} canManage={canManage} />
          )}
          <section className="space-y-3">
            <h2 className="flex items-center gap-2 font-display text-lg font-medium text-foreground">
              <Users className="h-4 w-4 text-text-muted" aria-hidden="true" />
              {canManage || mode === 'visible' ? t('groups.allGroups') : t('groups.myGroups')}
            </h2>
            <GroupsTable
              courseId={courseId}
              groups={groups}
              mode={mode}
              canManage={canManage}
              loading={groupsQuery.isPending}
              onDelete={setDeleting}
            />
          </section>
        </>
      )}

      {autoAssigning && (
        <AutoAssignDialog
          courseId={courseId}
          groups={groups}
          onClose={() => setAutoAssigning(false)}
          onAssigned={(result) =>
            setFeedback(
              t('groups.autoAssign.done', {
                students: formatNumber(result.assigned_count),
                groups: formatNumber(result.groups.length),
              }),
            )
          }
        />
      )}

      {deleting !== null && (
        <ConfirmDialog
          title={t('groups.deleteTitle')}
          confirmLabel={t('groups.deleteConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('groups.manageForbidden') }}
          onConfirm={async () => {
            await remove.mutateAsync(deleting.id)
            setFeedback(t('groups.deleted', { name: deleting.name }))
          }}
          onClose={() => setDeleting(null)}
        >
          <p>{t('groups.deleteBody', { name: deleting.name })}</p>
          {deleting.member_count > 0 && (
            <p className="text-text-muted">
              {t('groups.deleteMembersNote', { count: formatNumber(deleting.member_count) })}
            </p>
          )}
        </ConfirmDialog>
      )}
    </div>
  )
}
