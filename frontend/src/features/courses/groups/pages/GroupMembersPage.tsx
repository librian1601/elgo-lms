import { Pencil, Search, UserPlus } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link, useParams } from 'react-router'
import { ApiError } from '../../../../api/types.ts'
import { useReturnToState } from '../../../../components/layout/formPageNavigation.ts'
import {
  Button,
  buttonClassName,
  Checkbox,
  Input,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../../components/ui/index.ts'
import { SafeContent } from '../../../../components/ui/SafeContent.tsx'
import { useAuthStore } from '../../../../core/auth/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../components/Feedback.tsx'
import { useCourseQuery } from '../../hooks/useCourseQueries.ts'
import { getCourseRoleLabel, toFormError } from '../../utils/format.ts'
import { courseRoute } from '../../utils/routes.ts'
import { GroupsPageHeader } from '../components/GroupsPageHeader.tsx'
import {
  useActiveParticipantsQuery,
  useCourseGroupMembersQuery,
  useCourseGroupMutations,
  useCourseGroupsQuery,
} from '../hooks.ts'
import { editGroupRoute, groupsRoute } from '../routes.ts'
import type { CourseGroup, CourseGroupMember } from '../types.ts'
import { groupCandidates, MAX_GROUP_MEMBERS_PER_REQUEST } from '../utils.ts'

/** Shown at once in the picker; a search narrows the rest. */
const PICKER_VISIBLE = 50

interface MemberPickerProps {
  readonly courseId: string
  readonly group: CourseGroup
  readonly members: readonly CourseGroupMember[]
  readonly onAdded: (count: number) => void
}

function MemberPicker({ courseId, group, members, onAdded }: MemberPickerProps) {
  const { t, locale, formatNumber } = useI18n()
  const participantsQuery = useActiveParticipantsQuery(courseId, true)
  const { addMembers } = useCourseGroupMutations(courseId)
  const [search, setSearch] = useState('')
  const [selected, setSelected] = useState<ReadonlySet<string>>(() => new Set())
  const [error, setError] = useState<string | null>(null)

  const candidates = useMemo(
    () => groupCandidates(participantsQuery.data ?? [], members, search, locale),
    [locale, members, participantsQuery.data, search],
  )
  const shown = candidates.slice(0, PICKER_VISIBLE)
  const allShownSelected = shown.length > 0 && shown.every((item) => selected.has(item.userId))
  // Anyone added meanwhile leaves the selection.
  const chosen = [...selected].filter((id) => !members.some((member) => member.user_id === id))

  const toggle = (userId: string) => {
    setError(null)
    setSelected((current) => {
      const next = new Set(current)
      if (next.has(userId)) {
        next.delete(userId)
      } else {
        next.add(userId)
      }
      return next
    })
  }

  const toggleShown = () => {
    setSelected((current) => {
      const next = new Set(current)
      for (const item of shown) {
        if (allShownSelected) {
          next.delete(item.userId)
        } else {
          next.add(item.userId)
        }
      }
      return next
    })
  }

  const add = async () => {
    if (chosen.length === 0) {
      return
    }
    setError(null)
    try {
      await addMembers.mutateAsync({
        groupId: group.id,
        userIds: chosen.slice(0, MAX_GROUP_MEMBERS_PER_REQUEST),
      })
      setSelected(new Set())
      setSearch('')
      onAdded(Math.min(chosen.length, MAX_GROUP_MEMBERS_PER_REQUEST))
    } catch (cause: unknown) {
      setError(
        toFormError(
          cause,
          { 400: t('groups.members.notParticipants'), 403: t('groups.manageForbidden') },
          undefined,
          locale,
        ).message,
      )
    }
  }

  return (
    <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
      <div className="space-y-1">
        <h2 className="font-display text-lg font-medium text-foreground">
          {t('groups.members.addTitle')}
        </h2>
        <p className="max-w-prose text-xs leading-relaxed text-text-muted">
          {t('groups.members.addDesc')}
        </p>
      </div>

      {error !== null && <ErrorNotice message={error} />}
      {participantsQuery.isError && (
        <ErrorNotice
          message={toFormError(participantsQuery.error, undefined, undefined, locale).message}
          onRetry={() => void participantsQuery.refetch()}
        />
      )}

      <Input
        label={t('groups.members.searchLabel')}
        name="candidate_search"
        type="search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        placeholder={t('groups.members.searchPlaceholder')}
        trailing={<Search className="h-4 w-4 text-text-muted" aria-hidden="true" />}
        autoComplete="off"
      />

      {participantsQuery.isPending ? (
        <p aria-live="polite" className="text-sm text-text-muted">
          {t('groups.members.loadingCandidates')}
        </p>
      ) : candidates.length === 0 ? (
        <p className="text-sm text-text-muted">
          {search.trim() !== '' ? t('groups.members.noMatch') : t('groups.members.noCandidates')}
        </p>
      ) : (
        <div className="space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-2">
            <Checkbox
              label={t('groups.members.selectShown', { count: formatNumber(shown.length) })}
              checked={allShownSelected}
              onChange={toggleShown}
            />
            {candidates.length > shown.length && (
              <span className="text-xs text-text-muted">
                {t('groups.members.moreCandidates', {
                  count: formatNumber(candidates.length - shown.length),
                })}
              </span>
            )}
          </div>
          <ul className="grid max-h-80 gap-x-6 gap-y-1 overflow-y-auto pe-1 sm:grid-cols-2">
            {shown.map((candidate) => (
              <li key={candidate.userId} className="min-w-0">
                <Checkbox
                  label={candidate.fullName}
                  hint={[
                    candidate.email ?? (candidate.username !== '' ? `@${candidate.username}` : ''),
                    getCourseRoleLabel(candidate.roleSlug, locale),
                  ]
                    .filter((part) => part !== '')
                    .join(' · ')}
                  checked={selected.has(candidate.userId)}
                  onChange={() => toggle(candidate.userId)}
                />
              </li>
            ))}
          </ul>
        </div>
      )}

      <div className="flex justify-end">
        <Button
          variant="primary"
          disabled={chosen.length === 0}
          loading={addMembers.isPending}
          onClick={() => void add()}
        >
          <UserPlus className="h-4 w-4" aria-hidden="true" />
          <span>
            {addMembers.isPending
              ? t('groups.members.adding')
              : t('groups.members.addSelected', { count: formatNumber(chosen.length) })}
          </span>
        </Button>
      </div>
    </section>
  )
}

/** The members of one group at /groups/:groupId/members, editable by managers. */
export function GroupMembersPage() {
  const { t, locale, formatDate, formatNumber } = useI18n()
  const { courseId = '', groupId = '' } = useParams()
  const currentUserId = useAuthStore((state) => state.user?.id)
  const returnTo = useReturnToState()
  const courseQuery = useCourseQuery(courseId)
  const groupsQuery = useCourseGroupsQuery(courseId)
  const membersQuery = useCourseGroupMembersQuery(courseId, groupId)
  const { removeMember } = useCourseGroupMutations(courseId)
  const [removing, setRemoving] = useState<CourseGroupMember | null>(null)
  const [feedback, setFeedback] = useState<string | null>(null)

  const group = groupsQuery.data?.items.find((candidate) => candidate.id === groupId)
  const canManage = groupsQuery.data?.can_manage ?? false
  const members = membersQuery.data?.items ?? []
  const listRoute = groupsRoute(courseId)
  const courseTitle = courseQuery.data?.title ?? t('groups.courseFallback')
  const failure = membersQuery.error ?? groupsQuery.error
  const status = failure instanceof ApiError ? failure.status : 0
  const missing = groupsQuery.data !== undefined && group === undefined

  const memberName = (member: CourseGroupMember): string =>
    member.user?.full_name ?? t('course.participants.unavailableAccount')

  return (
    <div className="space-y-6">
      <GroupsPageHeader
        title={group?.name ?? t('groups.members.title')}
        backTo={listRoute}
        breadcrumbs={[
          { label: courseTitle, to: courseRoute(courseId) },
          { label: t('groups.title'), to: listRoute },
          { label: group?.name ?? t('groups.members.title') },
        ]}
        meta={
          group !== undefined ? (
            <>
              {canManage && group.id_number !== undefined && (
                <span className="font-mono">{group.id_number}</span>
              )}
              <span className="tabular-nums">
                {t('groups.memberCount', { count: formatNumber(group.member_count) })}
              </span>
              {group.is_member && <span>{t('groups.yourGroup')}</span>}
            </>
          ) : undefined
        }
        actions={
          canManage && group !== undefined ? (
            <Link
              to={editGroupRoute(courseId, group.id)}
              state={returnTo}
              className={buttonClassName('secondary')}
            >
              <Pencil className="h-4 w-4" aria-hidden="true" />
              <span>{t('groups.members.editGroup')}</span>
            </Link>
          ) : undefined
        }
      >
        {group !== undefined && group.description !== '' && (
          <SafeContent
            content={group.description}
            format="html"
            className="pt-1 text-sm text-text-muted"
          />
        )}
      </GroupsPageHeader>

      {feedback !== null && (
        <div
          role="status"
          aria-live="polite"
          className="rounded-sm border border-success bg-success-soft px-4 py-2.5 text-sm text-success-foreground"
        >
          {feedback}
        </div>
      )}

      {status === 403 || status === 404 || missing ? (
        <section className="space-y-2 rounded-md border border-border bg-surface p-6 shadow-card">
          <h2 className="font-display text-lg font-medium text-foreground">
            {status === 403 ? t('formPage.forbiddenTitle') : t('groups.form.notFoundTitle')}
          </h2>
          <p className="max-w-prose text-sm text-text-muted">
            {status === 403 ? t('groups.members.forbiddenBody') : t('groups.form.notFoundBody')}
          </p>
        </section>
      ) : (
        <>
          {failure !== null && (
            <ErrorNotice
              message={toFormError(failure, undefined, undefined, locale).message}
              onRetry={() => {
                void groupsQuery.refetch()
                void membersQuery.refetch()
              }}
            />
          )}

          {canManage && group !== undefined && membersQuery.data !== undefined && (
            <MemberPicker
              courseId={courseId}
              group={group}
              members={members}
              onAdded={(count) =>
                setFeedback(t('groups.members.addedFeedback', { count: formatNumber(count) }))
              }
            />
          )}

          <section className="space-y-3">
            <h2 className="font-display text-lg font-medium text-foreground">
              {t('groups.members.title')}
            </h2>
            <Table>
              <TableHead>
                <TableRow>
                  <TableHeaderCell>{t('groups.members.colName')}</TableHeaderCell>
                  <TableHeaderCell>{t('groups.members.colRole')}</TableHeaderCell>
                  <TableHeaderCell>{t('groups.members.colAdded')}</TableHeaderCell>
                  {canManage && (
                    <TableHeaderCell className="text-end">
                      {t('groups.colActions')}
                    </TableHeaderCell>
                  )}
                </TableRow>
              </TableHead>
              <TableBody>
                {membersQuery.isPending ? (
                  <TableEmpty colSpan={canManage ? 4 : 3} message={t('groups.members.loading')} />
                ) : members.length === 0 ? (
                  <TableEmpty colSpan={canManage ? 4 : 3} message={t('groups.members.empty')} />
                ) : (
                  members.map((member) => {
                    const name = memberName(member)
                    return (
                      <TableRow key={member.user_id}>
                        <TableCell>
                          <span className="block max-w-64 min-w-40">
                            <span className="block truncate font-medium" title={name}>
                              {name}
                              {member.user_id === currentUserId && (
                                <span className="font-normal text-text-muted">
                                  {' '}
                                  {t('course.participants.you')}
                                </span>
                              )}
                            </span>
                            <span className="block truncate text-xs text-text-muted">
                              {member.user?.email ??
                                (member.user !== undefined ? `@${member.user.username}` : '')}
                            </span>
                          </span>
                        </TableCell>
                        <TableCell className="whitespace-nowrap">
                          {member.role_slug !== undefined
                            ? getCourseRoleLabel(member.role_slug, locale)
                            : t('groups.members.notEnrolled')}
                        </TableCell>
                        <TableCell className="text-xs whitespace-nowrap text-text-muted tabular-nums">
                          {formatDate(member.added_at, {
                            day: 'numeric',
                            month: 'short',
                            year: 'numeric',
                          })}
                        </TableCell>
                        {canManage && (
                          <TableCell className="text-end whitespace-nowrap">
                            <Button
                              variant="ghost-danger"
                              size="sm"
                              aria-label={t('groups.members.removeAria', { name })}
                              onClick={() => setRemoving(member)}
                            >
                              {t('groups.members.remove')}
                            </Button>
                          </TableCell>
                        )}
                      </TableRow>
                    )
                  })
                )}
              </TableBody>
            </Table>
          </section>
        </>
      )}

      {removing !== null && group !== undefined && (
        <ConfirmDialog
          title={t('groups.members.removeTitle')}
          confirmLabel={t('groups.members.removeConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('groups.manageForbidden') }}
          onConfirm={async () => {
            await removeMember.mutateAsync({ groupId: group.id, userId: removing.user_id })
            setFeedback(t('groups.members.removedFeedback', { name: memberName(removing) }))
          }}
          onClose={() => setRemoving(null)}
        >
          <p>{t('groups.members.removeBody', { name: memberName(removing), group: group.name })}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}
