import { Link2, Pencil, Unlink } from 'lucide-react'
import { useMemo, useState } from 'react'
import {
  Button,
  Dialog,
  Select,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { getCourseRoleLabel, isCourseRole, toFormError } from '../../courses/utils/format.ts'
import {
  useCourseCohortSyncMutations,
  useCourseCohortSyncsQuery,
  useEligibleCourseCohortsQuery,
} from '../hooks/useCohortQueries.ts'
import type { CourseCohortSync, CourseRole } from '../types.ts'

const COURSE_ROLES: readonly CourseRole[] = ['student', 'teacher']

interface LinkCohortDialogProps {
  readonly courseId: string
  readonly linkedCohortIds: ReadonlySet<string>
  readonly onClose: () => void
}

function LinkCohortDialog({ courseId, linkedCohortIds, onClose }: LinkCohortDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const eligibleQuery = useEligibleCourseCohortsQuery(courseId, '', true)
  const { create } = useCourseCohortSyncMutations(courseId)

  const [cohortId, setCohortId] = useState('')
  const [roleSlug, setRoleSlug] = useState<CourseRole>('student')
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [fieldError, setFieldError] = useState<string | undefined>(undefined)

  const available = useMemo(
    () => (eligibleQuery.data?.items ?? []).filter((cohort) => !linkedCohortIds.has(cohort.id)),
    [eligibleQuery.data, linkedCohortIds],
  )

  const handleSubmit = async (): Promise<void> => {
    setSubmitError(null)
    setFieldError(undefined)
    if (cohortId === '') {
      setFieldError(t('course.cohortSyncs.cohortRequired'))
      return
    }
    try {
      await create.mutateAsync({ cohort_id: cohortId, role_slug: roleSlug })
      onClose()
    } catch (cause: unknown) {
      const formErr = toFormError(
        cause,
        {
          403: t('course.cohortSyncs.forbidden'),
          409: t('course.cohortSyncs.conflict'),
        },
        { cohort_sync_exists: t('course.cohortSyncs.conflict') },
        locale,
      )
      setSubmitError(formErr.message)
      if (formErr.fields['cohort_id'] !== undefined) {
        setFieldError(formErr.fields['cohort_id'])
      }
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('course.cohortSyncs.dialogTitle')}
      description={t('course.cohortSyncs.dialogDesc')}
      size="md"
      footer={
        <>
          <Button disabled={create.isPending} onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="primary"
            loading={create.isPending}
            disabled={available.length === 0 || cohortId === ''}
            onClick={() => void handleSubmit()}
          >
            {create.isPending ? t('course.cohortSyncs.submitting') : t('course.cohortSyncs.submit')}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {submitError !== null && <ErrorNotice message={submitError} />}
        {eligibleQuery.isError && (
          <ErrorNotice
            message={toFormError(eligibleQuery.error, undefined, undefined, locale).message}
            onRetry={() => void eligibleQuery.refetch()}
          />
        )}

        <Select
          label={t('course.cohortSyncs.cohortLabel')}
          name="cohort_id"
          value={cohortId}
          onChange={(event) => {
            setCohortId(event.target.value)
            setFieldError(undefined)
          }}
          placeholder={
            eligibleQuery.isPending
              ? t('course.cohortSyncs.cohortLoading')
              : available.length === 0
                ? t('course.cohortSyncs.noAvailableCohorts')
                : t('course.cohortSyncs.cohortPlaceholder')
          }
          options={available.map((cohort) => {
            const idPart = cohort.id_number !== undefined && cohort.id_number !== ''
              ? ` [${cohort.id_number}]`
              : ''
            const scopePart =
              cohort.scope === 'system' ? t('cohorts.scopeSystem') : t('cohorts.scopeCategory')
            return {
              value: cohort.id,
              label: `${cohort.name}${idPart} — ${scopePart} (${formatNumber(cohort.member_count)})`,
            }
          })}
          disabled={eligibleQuery.isPending || available.length === 0 || create.isPending}
          error={fieldError}
          required
        />

        <div className="sm:max-w-xs">
          <Select
            label={t('course.cohortSyncs.roleLabel')}
            name="role_slug"
            value={roleSlug}
            onChange={(event) => {
              if (isCourseRole(event.target.value)) {
                setRoleSlug(event.target.value)
              }
            }}
            options={COURSE_ROLES.map((role) => ({
              value: role,
              label: getCourseRoleLabel(role, locale),
            }))}
            disabled={create.isPending}
          />
        </div>
      </div>
    </Dialog>
  )
}

export interface CourseCohortSyncsSectionProps {
  readonly courseId: string
  readonly canManageSyncs: boolean
  readonly showEditModeHint: boolean
}

export function CourseCohortSyncsSection({
  courseId,
  canManageSyncs,
  showEditModeHint,
}: CourseCohortSyncsSectionProps) {
  const { t, locale, formatNumber } = useI18n()
  const syncsQuery = useCourseCohortSyncsQuery(courseId)
  const { remove } = useCourseCohortSyncMutations(courseId)
  const [linking, setLinking] = useState(false)
  const [unlinking, setUnlinking] = useState<CourseCohortSync | null>(null)

  const syncItems = syncsQuery.data?.items
  const syncs = syncItems ?? []
  const linkedCohortIds = useMemo(
    () => new Set((syncItems ?? []).map((item) => item.cohort_id)),
    [syncItems],
  )

  return (
    <section className="space-y-4 border-t border-border pt-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h3 className="font-display text-lg font-medium text-foreground">
            {t('course.cohortSyncs.title')}
          </h3>
          <p className="max-w-prose text-xs leading-relaxed text-text-muted">
            {t('course.cohortSyncs.subtitle')}
          </p>
        </div>

        {canManageSyncs && (
          <Button variant="secondary" onClick={() => setLinking(true)}>
            <Link2 className="h-4 w-4" aria-hidden="true" />
            <span>{t('course.cohortSyncs.addButton')}</span>
          </Button>
        )}
      </div>

      {showEditModeHint && (
        <p className="flex items-center gap-2 rounded-sm border border-border bg-surface-muted/60 px-3 py-2 text-xs text-text-muted">
          <Pencil className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <span>{t('course.cohortSyncs.editModeHint')}</span>
        </p>
      )}

      {syncsQuery.isError && (
        <ErrorNotice
          message={toFormError(syncsQuery.error, undefined, undefined, locale).message}
          onRetry={() => void syncsQuery.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>{t('course.cohortSyncs.colCohort')}</TableHeaderCell>
            <TableHeaderCell>{t('course.cohortSyncs.colScope')}</TableHeaderCell>
            <TableHeaderCell>{t('course.cohortSyncs.colMembers')}</TableHeaderCell>
            <TableHeaderCell>{t('course.cohortSyncs.colRole')}</TableHeaderCell>
            {canManageSyncs && (
              <TableHeaderCell className="text-end">
                {t('course.cohortSyncs.colActions')}
              </TableHeaderCell>
            )}
          </TableRow>
        </TableHead>
        <TableBody>
          {syncsQuery.isPending ? (
            <TableEmpty
              colSpan={canManageSyncs ? 5 : 4}
              message={t('course.cohortSyncs.loading')}
            />
          ) : syncs.length === 0 ? (
            <TableEmpty colSpan={canManageSyncs ? 5 : 4} message={t('course.cohortSyncs.empty')} />
          ) : (
            syncs.map((sync) => (
              <TableRow key={sync.id}>
                <TableCell>
                  <div className="min-w-40">
                    <p className="font-medium text-foreground">{sync.cohort_name}</p>
                    {sync.cohort_id_number !== undefined && sync.cohort_id_number !== '' && (
                      <p className="font-mono text-xs text-text-muted">{sync.cohort_id_number}</p>
                    )}
                  </div>
                </TableCell>
                <TableCell className="text-sm text-text-muted">
                  {sync.cohort_scope === 'system'
                    ? t('cohorts.scopeSystem')
                    : t('cohorts.scopeCategory')}
                </TableCell>
                <TableCell mono className="text-text-muted tabular-nums">
                  {formatNumber(sync.member_count)}
                </TableCell>
                <TableCell className="whitespace-nowrap">
                  {getCourseRoleLabel(sync.role_slug, locale)}
                </TableCell>
                {canManageSyncs && (
                  <TableCell className="text-end whitespace-nowrap">
                    <Button
                      variant="ghost-danger"
                      size="sm"
                      aria-label={t('course.cohortSyncs.unlinkAria', { name: sync.cohort_name })}
                      onClick={() => setUnlinking(sync)}
                    >
                      <Unlink className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{t('course.cohortSyncs.unlink')}</span>
                    </Button>
                  </TableCell>
                )}
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>

      {linking && (
        <LinkCohortDialog
          courseId={courseId}
          linkedCohortIds={linkedCohortIds}
          onClose={() => setLinking(false)}
        />
      )}

      {unlinking !== null && (
        <ConfirmDialog
          title={t('course.cohortSyncs.unlinkTitle')}
          confirmLabel={t('course.cohortSyncs.unlinkConfirm')}
          pendingLabel={t('course.cohortSyncs.unlinking')}
          errorByStatus={{ 403: t('course.cohortSyncs.forbidden') }}
          onConfirm={() => remove.mutateAsync(unlinking.id)}
          onClose={() => setUnlinking(null)}
        >
          <p>
            {t('course.cohortSyncs.unlinkBodyPrefix')}{' '}
            <span className="font-semibold">{unlinking.cohort_name}</span>.
          </p>
          <p className="text-text-muted">{t('course.cohortSyncs.unlinkBodyWarning')}</p>
        </ConfirmDialog>
      )}
    </section>
  )
}
