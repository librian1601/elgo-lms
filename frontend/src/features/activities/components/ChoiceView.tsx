import { Check, ChevronDown, ChevronUp, Clock, Download, Lock, Users } from 'lucide-react'
import { useMemo, useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import { Button, StatusIndicator, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { saveFile } from '../../gradebook/utils/format.ts'
import { exportChoiceCsv } from '../choice/api.ts'
import {
  choiceBarDenominator,
  computeChoicePercent,
  sameSelection,
  toggleOptionSelection,
} from '../choice/guards.ts'
import type { Choice, ChoiceOption } from '../choice/types.ts'
import { useChoiceQuery, useSubmitChoiceResponseMutation } from '../choice/useChoiceQueries.ts'
import { useNow } from '../hooks/useNow.ts'
import { formatDateTime } from '../utils/format.ts'

export interface ChoiceViewProps {
  readonly courseId: string
  readonly activityId: string
}

function mapChoiceError(
  cause: unknown,
  t: ReturnType<typeof useI18n>['t'],
  locale: ReturnType<typeof useI18n>['locale'],
): string {
  if (cause instanceof ApiError) {
    switch (cause.code) {
      case 'choice_option_full':
        return t('activity.choice.errOptionFull')
      case 'choice_update_not_allowed':
        return t('activity.choice.errUpdateNotAllowed')
      case 'choice_closed':
        return t('activity.choice.errClosed')
      case 'choice_not_open':
        return t('activity.choice.errNotOpen')
    }
  }
  return toFormError(cause, undefined, undefined, locale).message
}

function ChoiceStatusMeta({ choice, nowMs }: { readonly choice: Choice; readonly nowMs: number }) {
  const { t, locale } = useI18n()
  const notOpenYet =
    !choice.is_open &&
    choice.open_at !== null &&
    choice.open_at !== undefined &&
    Date.parse(choice.open_at) > nowMs

  const statusTone = choice.is_open ? 'success' : notOpenYet ? 'warning' : 'neutral'
  const statusLabel = choice.is_open
    ? t('activity.choice.statusOpen')
    : notOpenYet
      ? t('activity.choice.statusNotOpen')
      : t('activity.choice.statusClosed')

  return (
    <div className="flex flex-wrap items-center gap-2 text-xs text-text-muted">
      <StatusIndicator label={statusLabel} tone={statusTone} variant="badge" />
      <span className="rounded-sm border border-border bg-surface-muted px-2 py-0.5 font-medium text-text-muted">
        {choice.allow_multiple ? t('activity.choice.modeMultiple') : t('activity.choice.modeSingle')}
      </span>
      <span className="rounded-sm border border-border bg-surface-muted px-2 py-0.5 font-medium text-text-muted">
        {choice.allow_update
          ? t('activity.choice.modeUpdateAllowed')
          : t('activity.choice.modeUpdateLocked')}
      </span>
      {choice.open_at !== null && choice.open_at !== undefined && (
        <span className="inline-flex items-center gap-1">
          <Clock className="h-3.5 w-3.5" aria-hidden="true" />
          {t('activity.choice.windowOpenFrom', { date: formatDateTime(choice.open_at, locale) })}
        </span>
      )}
      {choice.close_at !== null && choice.close_at !== undefined && (
        <span className="inline-flex items-center gap-1">
          <Clock className="h-3.5 w-3.5" aria-hidden="true" />
          {t('activity.choice.windowCloseAt', { date: formatDateTime(choice.close_at, locale) })}
        </span>
      )}
    </div>
  )
}

function ChoiceOptionResultsBar({
  option,
  denominator,
  isSelected,
}: {
  readonly option: ChoiceOption
  readonly denominator: number
  readonly isSelected: boolean
}) {
  const { t, locale } = useI18n()
  const [expanded, setExpanded] = useState(false)
  const count = option.response_count ?? 0
  const percent = computeChoicePercent(count, denominator)
  const respondents = option.respondents ?? []

  return (
    <div className="space-y-2 border-b border-border pb-4 last:border-b-0 last:pb-0">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-medium text-foreground">{option.label}</span>
          {isSelected && (
            <span className="inline-flex items-center gap-1 rounded-sm bg-activity-choice-bg px-1.5 py-0.5 text-xs font-medium text-activity-choice-fg">
              <Check className="h-3 w-3" aria-hidden="true" />
              {t('activity.choice.mySelectionBadge')}
            </span>
          )}
          {option.max_answers !== null && option.max_answers !== undefined && (
            <span className="font-mono text-xs tabular-nums text-text-muted">
              {option.is_full
                ? t('activity.choice.slotFull')
                : t('activity.choice.slotsRemaining', {
                    remaining: option.remaining_slots ?? 0,
                    max: option.max_answers,
                  })}
            </span>
          )}
        </div>
        <span className="font-mono text-xs tabular-nums text-text-muted">
          {t('activity.choice.votesCount', { count, percent })}
        </span>
      </div>

      <div
        role="progressbar"
        aria-valuenow={percent}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-label={option.label}
        className="h-2.5 w-full overflow-hidden rounded-full bg-surface-muted"
      >
        <div
          className={cn(
            'h-full rounded-full transition-all',
            isSelected ? 'bg-primary' : 'bg-activity-choice-fg',
          )}
          style={{ width: `${percent}%` }}
        />
      </div>

      {respondents.length > 0 && (
        <div className="pt-1">
          <button
            type="button"
            onClick={() => setExpanded((open) => !open)}
            className="inline-flex items-center gap-1.5 text-xs font-medium text-primary hover:underline"
          >
            <Users className="h-3.5 w-3.5" aria-hidden="true" />
            <span>
              {expanded
                ? t('activity.choice.respondentsToggleHide')
                : t('activity.choice.respondentsToggleShow', { count: respondents.length })}
            </span>
            {expanded ? (
              <ChevronUp className="h-3.5 w-3.5" aria-hidden="true" />
            ) : (
              <ChevronDown className="h-3.5 w-3.5" aria-hidden="true" />
            )}
          </button>

          {expanded && (
            <ul className="mt-2 divide-y divide-border rounded-md border border-border bg-bg/50 px-3">
              {respondents.map((person) => (
                <li
                  key={`${option.id}:${person.user_id}`}
                  className="flex flex-wrap items-center justify-between gap-2 py-2 text-xs"
                >
                  <div className="min-w-0">
                    <span className="font-medium text-foreground">{person.full_name}</span>
                    {person.email !== undefined && person.email !== '' && (
                      <span className="ms-2 text-text-muted">{person.email}</span>
                    )}
                  </div>
                  <span className="font-mono tabular-nums text-text-muted">
                    {formatDateTime(person.responded_at, locale)}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  )
}

function ChoiceWorkspace({ choice, courseId }: { readonly choice: Choice; readonly courseId: string }) {
  const { t, locale } = useI18n()
  const submitMutation = useSubmitChoiceResponseMutation(choice.activity.id)
  const [draftSelection, setDraftSelection] = useState<readonly string[] | null>(null)
  const [voteError, setVoteError] = useState<string | null>(null)
  const [savedNotice, setSavedNotice] = useState(false)
  const [exportError, setExportError] = useState<string | null>(null)
  const [exporting, setExporting] = useState(false)

  const selected = draftSelection ?? choice.my_option_ids
  const hasVoted = choice.my_option_ids.length > 0
  const unchanged = sameSelection(selected, choice.my_option_ids)
  const nowMs = useNow()
  const notOpenYet =
    !choice.is_open &&
    choice.open_at !== null &&
    choice.open_at !== undefined &&
    Date.parse(choice.open_at) > nowMs

  const slotContext = useMemo(
    () => ({ courseId, activityId: choice.activity.id }),
    [courseId, choice.activity.id],
  )

  const handleToggle = (optionId: string) => {
    if (!choice.can_respond) {
      return
    }
    setVoteError(null)
    setSavedNotice(false)
    setDraftSelection(toggleOptionSelection(selected, optionId, choice.allow_multiple))
  }

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (selected.length === 0) {
      setVoteError(t('activity.choice.errSelectOne'))
      return
    }
    setVoteError(null)
    setSavedNotice(false)
    try {
      await submitMutation.mutateAsync(selected)
      setDraftSelection(null)
      setSavedNotice(true)
    } catch (cause: unknown) {
      setVoteError(mapChoiceError(cause, t, locale))
    }
  }

  const handleExport = async () => {
    setExporting(true)
    setExportError(null)
    try {
      const file = await exportChoiceCsv(choice.activity.id)
      saveFile(file.blob, file.filename ?? `choice-${choice.activity.id}.csv`)
    } catch (cause: unknown) {
      setExportError(
        toFormError(cause, { 403: t('activity.choice.exportForbidden') }, undefined, locale).message,
      )
    } finally {
      setExporting(false)
    }
  }

  const denominator = choiceBarDenominator(choice.options, choice.total_responses)
  const totalCount = choice.total_responses ?? 0

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <ChoiceStatusMeta choice={choice} nowMs={nowMs} />
        {choice.can_manage && (
          <Button variant="secondary" size="sm" loading={exporting} onClick={() => void handleExport()}>
            <Download className="h-4 w-4" aria-hidden="true" />
            <span>
              {exporting ? t('activity.choice.exportingCsv') : t('activity.choice.exportCsv')}
            </span>
          </Button>
        )}
      </div>

      {exportError !== null && <ErrorNotice message={exportError} />}

      <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card">
        <h2 className="font-display text-lg font-semibold text-foreground">
          {t('activity.choice.voteHeading')}
        </h2>

        {!choice.is_open && (
          <div
            role="status"
            className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground"
          >
            {notOpenYet ? t('activity.choice.notOpenNotice') : t('activity.choice.closedNotice')}
          </div>
        )}

        {choice.is_open && hasVoted && !choice.allow_update && (
          <div
            role="status"
            className="flex items-center gap-2 rounded-sm border border-border bg-surface-muted px-3.5 py-2.5 text-sm text-text-muted"
          >
            <Lock className="h-4 w-4 shrink-0" aria-hidden="true" />
            <span>{t('activity.choice.alreadyVotedLocked')}</span>
          </div>
        )}

        {savedNotice && (
          <div
            role="status"
            aria-live="polite"
            className="rounded-sm border border-success bg-success-soft px-3.5 py-2.5 text-sm text-success-foreground"
          >
            {t('activity.choice.savedNotice')}
          </div>
        )}

        {voteError !== null && <ErrorNotice message={voteError} />}

        <form onSubmit={(event) => void handleSubmit(event)} className="space-y-4">
          <div
            role={choice.allow_multiple ? 'group' : 'radiogroup'}
            aria-label={t('activity.choice.voteHeading')}
            className="space-y-2.5"
          >
            {choice.options.map((option) => {
              const isChecked = selected.includes(option.id)
              const alreadyMine = choice.my_option_ids.includes(option.id)
              const blockedByQuota = option.is_full && !alreadyMine
              const disabled = !choice.can_respond || blockedByQuota

              return (
                <label
                  key={option.id}
                  className={cn(
                    'flex items-start justify-between gap-3 rounded-md border px-4 py-3 transition-colors',
                    isChecked
                      ? 'border-primary bg-activity-choice-bg/40'
                      : 'border-border bg-surface',
                    disabled
                      ? 'cursor-not-allowed opacity-70'
                      : 'cursor-pointer hover:border-primary/60',
                  )}
                >
                  <div className="flex min-w-0 items-start gap-3">
                    <input
                      type={choice.allow_multiple ? 'checkbox' : 'radio'}
                      name={`choice-${choice.activity.id}`}
                      checked={isChecked}
                      disabled={disabled}
                      onChange={() => handleToggle(option.id)}
                      className="mt-1 h-4 w-4 shrink-0 accent-primary"
                    />
                    <div className="min-w-0 space-y-0.5">
                      <span className="block text-sm font-medium text-foreground">
                        {option.label}
                      </span>
                      {alreadyMine && (
                        <span className="inline-flex items-center gap-1 text-xs font-medium text-primary">
                          <Check className="h-3.5 w-3.5" aria-hidden="true" />
                          {t('activity.choice.mySelectionBadge')}
                        </span>
                      )}
                    </div>
                  </div>

                  {option.max_answers !== null && option.max_answers !== undefined && (
                    <StatusIndicator
                      variant="badge"
                      tone={option.is_full ? 'danger' : 'neutral'}
                      className="shrink-0 font-mono tabular-nums"
                      label={
                        option.is_full
                          ? t('activity.choice.slotFull')
                          : t('activity.choice.slotsRemaining', {
                              remaining: option.remaining_slots ?? 0,
                              max: option.max_answers,
                            })
                      }
                    />
                  )}
                </label>
              )
            })}
          </div>

          {choice.can_respond && (
            <div className="flex items-center gap-3 pt-1">
              <Button
                type="submit"
                loading={submitMutation.isPending}
                disabled={selected.length === 0 || (hasVoted && unchanged)}
              >
                {submitMutation.isPending
                  ? t('activity.choice.savingVote')
                  : hasVoted
                    ? t('activity.choice.updateVote')
                    : t('activity.choice.submitVote')}
              </Button>
            </div>
          )}
        </form>
      </section>

      <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h2 className="font-display text-lg font-semibold text-foreground">
            {t('activity.choice.resultsHeading')}
          </h2>
          {choice.results_visible && (
            <span className="font-mono text-xs tabular-nums text-text-muted">
              {totalCount === 1
                ? t('activity.choice.totalRespondentsOne')
                : t('activity.choice.totalRespondents', { count: totalCount })}
            </span>
          )}
        </div>

        {choice.results_visible ? (
          totalCount === 0 ? (
            <p className="text-sm text-text-muted">{t('activity.choice.noResponsesYet')}</p>
          ) : (
            <div className="space-y-4">
              {choice.options.map((option) => (
                <ChoiceOptionResultsBar
                  key={option.id}
                  option={option}
                  denominator={denominator}
                  isSelected={choice.my_option_ids.includes(option.id)}
                />
              ))}
            </div>
          )
        ) : (
          <p className="text-sm text-text-muted">
            {choice.show_results === 'never'
              ? t('activity.choice.resultsHiddenNever')
              : choice.show_results === 'after_close'
                ? t('activity.choice.resultsHiddenAfterClose')
                : t('activity.choice.resultsHiddenAfterAnswer')}
          </p>
        )}
      </section>

      <ExtensionSlot name="activity.choice.footer" context={slotContext} />
    </div>
  )
}

/** Lazy-loaded Choice / Poll workspace mounted by ActivityRegistryView. */
export function ChoiceView({ courseId, activityId }: ChoiceViewProps) {
  const { t, locale } = useI18n()
  const query = useChoiceQuery(activityId)

  if (query.isPending) {
    return (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.choice.loading')}
      </p>
    )
  }

  if (query.isError) {
    return (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    )
  }

  return <ChoiceWorkspace key={query.data.activity.id} choice={query.data} courseId={courseId} />
}
