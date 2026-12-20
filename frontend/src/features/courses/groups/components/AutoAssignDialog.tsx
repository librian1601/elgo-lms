import { useState } from 'react'
import { Button, Checkbox, Dialog, Input } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'
import { ErrorNotice } from '../../components/Feedback.tsx'
import { toFormError } from '../../utils/format.ts'
import { useCourseGroupMutations } from '../hooks.ts'
import type { AutoAssignCourseGroupsResult, CourseGroup } from '../types.ts'
import {
  autoGroupNames,
  MAX_AUTO_GROUPS,
  MAX_AUTO_PREFIX_LENGTH,
  MIN_AUTO_GROUPS,
  takenGroupNames,
  validateAutoAssign,
} from '../utils.ts'
import type { AutoAssignDraft, AutoAssignErrors } from '../utils.ts'

export interface AutoAssignDialogProps {
  readonly courseId: string
  readonly groups: readonly CourseGroup[]
  readonly onClose: () => void
  /** Called with the groups made, after the dialog has closed. */
  readonly onAssigned: (result: AutoAssignCourseGroupsResult) => void
}

const INITIAL_DRAFT: AutoAssignDraft = { namePrefix: '', groupCount: '4', onlyUngrouped: true }

/**
 * Splits the students evenly over new groups. The server plans first (a dry
 * run), so what is shown is exactly what will be created.
 */
export function AutoAssignDialog({ courseId, groups, onClose, onAssigned }: AutoAssignDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const { autoAssign } = useCourseGroupMutations(courseId)
  const [draft, setDraft] = useState<AutoAssignDraft>(() => ({
    ...INITIAL_DRAFT,
    namePrefix: t('groups.autoAssign.defaultPrefix'),
  }))
  const [errors, setErrors] = useState<AutoAssignErrors>({})
  const [serverError, setServerError] = useState<string | null>(null)
  const [serverFields, setServerFields] = useState<Readonly<Record<string, string>>>({})
  const [preview, setPreview] = useState<AutoAssignCourseGroupsResult | null>(null)
  const pending = autoAssign.isPending

  const change = (patch: Partial<AutoAssignDraft>) => {
    setDraft((current) => ({ ...current, ...patch }))
    // A changed request needs a new plan.
    setPreview(null)
    setServerError(null)
    setServerFields({})
  }

  const count = Number(draft.groupCount)
  const plannedNames =
    Number.isInteger(count) && count >= MIN_AUTO_GROUPS && count <= MAX_AUTO_GROUPS
      ? autoGroupNames(draft.namePrefix, count)
      : []
  const taken = takenGroupNames(plannedNames, groups)

  const fieldMessage = (field: keyof AutoAssignErrors): string | undefined => {
    const problem = errors[field]
    if (problem === 'required') {
      return t('groups.fieldRequired')
    }
    if (problem === 'too_long') {
      return t('groups.autoAssign.prefixTooLong', { max: formatNumber(MAX_AUTO_PREFIX_LENGTH) })
    }
    if (problem === 'out_of_range') {
      return t('groups.autoAssign.countRange', {
        min: formatNumber(MIN_AUTO_GROUPS),
        max: formatNumber(MAX_AUTO_GROUPS),
      })
    }
    return serverFields[field]
  }

  const run = async (dryRun: boolean) => {
    const found = validateAutoAssign(draft)
    setErrors(found)
    if (Object.keys(found).length > 0) {
      return
    }
    setServerError(null)
    setServerFields({})
    try {
      const result = await autoAssign.mutateAsync({
        name_prefix: draft.namePrefix,
        group_count: count,
        only_ungrouped: draft.onlyUngrouped,
        dry_run: dryRun,
      })
      if (dryRun) {
        setPreview(result)
        return
      }
      onClose()
      onAssigned(result)
    } catch (cause: unknown) {
      const failure = toFormError(
        cause,
        { 403: t('groups.manageForbidden') },
        { group_name_taken: t('groups.autoAssign.nameTaken') },
        locale,
      )
      setServerError(failure.message)
      setServerFields(failure.fields)
      setPreview(null)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('groups.autoAssign.title')}
      description={t('groups.autoAssign.description')}
      size="lg"
      preventClose={pending}
      closeOnBackdrop={false}
      footer={
        <>
          <Button onClick={onClose} disabled={pending}>
            {t('common.cancel')}
          </Button>
          {preview === null ? (
            <Button variant="primary" loading={pending} onClick={() => void run(true)}>
              {pending ? t('groups.autoAssign.previewing') : t('groups.autoAssign.preview')}
            </Button>
          ) : (
            <Button
              variant="primary"
              loading={pending}
              disabled={preview.assigned_count === 0}
              onClick={() => void run(false)}
            >
              {pending
                ? t('groups.autoAssign.creating')
                : t('groups.autoAssign.create', { count: formatNumber(preview.groups.length) })}
            </Button>
          )}
        </>
      }
    >
      <div className="space-y-5">
        {serverError !== null && <ErrorNotice message={serverError} />}

        <div className="grid gap-4 sm:grid-cols-[1fr_10rem]">
          <Input
            label={t('groups.autoAssign.prefixLabel')}
            name="name_prefix"
            value={draft.namePrefix}
            onChange={(event) => change({ namePrefix: event.target.value })}
            hint={
              plannedNames.length > 0
                ? t('groups.autoAssign.prefixHint', {
                    first: plannedNames[0] ?? '',
                    last: plannedNames[plannedNames.length - 1] ?? '',
                  })
                : undefined
            }
            error={fieldMessage('name_prefix')}
            maxLength={MAX_AUTO_PREFIX_LENGTH + 1}
            autoComplete="off"
            required
          />
          <Input
            label={t('groups.autoAssign.countLabel')}
            name="group_count"
            type="number"
            inputMode="numeric"
            min={MIN_AUTO_GROUPS}
            max={MAX_AUTO_GROUPS}
            step={1}
            value={draft.groupCount}
            onChange={(event) => change({ groupCount: event.target.value })}
            error={fieldMessage('group_count')}
            required
          />
        </div>

        <Checkbox
          label={t('groups.autoAssign.onlyUngroupedLabel')}
          hint={t('groups.autoAssign.onlyUngroupedHint')}
          checked={draft.onlyUngrouped}
          onChange={(event) => change({ onlyUngrouped: event.target.checked })}
        />

        {taken.length > 0 && (
          <p role="alert" className="text-sm text-danger">
            {t('groups.autoAssign.namesTaken', { names: taken.slice(0, 3).join(', ') })}
          </p>
        )}

        {preview !== null && (
          <section aria-live="polite" className="space-y-3 border-t border-border pt-4">
            <h3 className="text-sm font-semibold text-foreground">
              {preview.assigned_count === 0
                ? t('groups.autoAssign.previewEmpty')
                : t('groups.autoAssign.previewSummary', {
                    students: formatNumber(preview.assigned_count),
                    groups: formatNumber(preview.groups.length),
                  })}
            </h3>
            {preview.assigned_count > 0 && (
              <ul className="grid max-h-72 gap-x-6 gap-y-3 overflow-y-auto pe-1 sm:grid-cols-2">
                {preview.groups.map((group) => (
                  <li key={group.name} className="min-w-0 space-y-0.5">
                    <p className="flex items-baseline justify-between gap-2 text-sm">
                      <span className="truncate font-medium text-foreground">{group.name}</span>
                      <span className="shrink-0 text-xs text-text-muted tabular-nums">
                        {t('groups.memberCount', { count: formatNumber(group.members.length) })}
                      </span>
                    </p>
                    <p className="line-clamp-2 text-xs text-text-muted">
                      {group.members.map((member) => member.full_name).join(', ') ||
                        t('groups.autoAssign.previewNoMembers')}
                    </p>
                  </li>
                ))}
              </ul>
            )}
          </section>
        )}
      </div>
    </Dialog>
  )
}
