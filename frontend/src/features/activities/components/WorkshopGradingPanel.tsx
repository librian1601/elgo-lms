import { Calculator, Download, Pencil } from 'lucide-react'
import { useState } from 'react'
import { Button, Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { saveFile } from '../../gradebook/utils/format.ts'
import { formatDateTime, formatScore } from '../utils/format.ts'
import { exportWorkshopGradesCsv } from '../workshop/api.ts'
import { parseOptionalGradeOverride } from '../workshop/guards.ts'
import type { WorkshopDetail, WorkshopGradeRow } from '../workshop/types.ts'
import { useWorkshopGradesQuery, useWorkshopMutations } from '../workshop/useWorkshopQueries.ts'

export interface WorkshopGradingPanelProps {
  readonly courseId: string
  readonly detail: WorkshopDetail
}

export function WorkshopGradingPanel({ courseId, detail }: WorkshopGradingPanelProps) {
  const { t, locale } = useI18n()
  const activityId = detail.activity.id
  const query = useWorkshopGradesQuery(activityId)
  const { calculateGrades, overrideSubmissionGrade, overrideAssessmentGrade } =
    useWorkshopMutations(courseId, activityId)

  const [editingRow, setEditingRow] = useState<WorkshopGradeRow | null>(null)
  const [subOverrideInput, setSubOverrideInput] = useState('')
  const [feedbackInput, setFeedbackInput] = useState('')
  const [assOverrideInput, setAssOverrideInput] = useState('')
  const [formErrors, setFormErrors] = useState<Readonly<Record<string, string>>>({})
  const [actionError, setActionError] = useState<string | null>(null)
  const [statusNotice, setStatusNotice] = useState<string | null>(null)
  const [exporting, setExporting] = useState(false)

  const canCalculate =
    detail.settings.phase === 'grading' || detail.settings.phase === 'closed'

  const openOverrideEditor = (row: WorkshopGradeRow) => {
    setEditingRow(row)
    setSubOverrideInput(
      row.override_submission_grade !== undefined ? String(row.override_submission_grade) : '',
    )
    setFeedbackInput(row.teacher_feedback ?? '')
    setAssOverrideInput(
      row.override_assessment_grade !== undefined ? String(row.override_assessment_grade) : '',
    )
    setFormErrors({})
    setActionError(null)
  }

  const handleCalculate = async () => {
    setActionError(null)
    setStatusNotice(null)
    try {
      await calculateGrades.mutateAsync()
      setStatusNotice(t('activity.workshop.gradesPublishedNotice'))
    } catch (cause: unknown) {
      setActionError(
        toFormError(
          cause,
          { 403: t('activity.workshop.forbidden') },
          { workshop_phase_closed: t('activity.workshop.errCalculatePhase') },
          locale,
        ).message,
      )
    }
  }

  const handleExport = async () => {
    setExporting(true)
    setActionError(null)
    try {
      const file = await exportWorkshopGradesCsv(activityId)
      saveFile(file.blob, file.filename ?? `workshop-${activityId}-grades.csv`)
    } catch (cause: unknown) {
      setActionError(
        toFormError(cause, { 403: t('activity.workshop.forbidden') }, undefined, locale).message,
      )
    } finally {
      setExporting(false)
    }
  }

  const handleSaveOverrides = async (event: React.FormEvent) => {
    event.preventDefault()
    if (editingRow === null) {
      return
    }
    setFormErrors({})
    setActionError(null)
    setStatusNotice(null)

    const nextErrors: Record<string, string> = {}
    const parsedSub =
      editingRow.submission_id !== undefined
        ? parseOptionalGradeOverride(subOverrideInput, detail.settings.submission_max_score)
        : { ok: true as const, value: null }
    if (!parsedSub.ok) {
      nextErrors['override_submission'] = t('activity.workshop.errGradeRange', {
        max: formatScore(detail.settings.submission_max_score, locale),
      })
    }

    const parsedAss =
      editingRow.allocations_total > 0
        ? parseOptionalGradeOverride(assOverrideInput, detail.settings.assessment_max_score)
        : { ok: true as const, value: null }
    if (!parsedAss.ok) {
      nextErrors['override_assessment'] = t('activity.workshop.errGradeRange', {
        max: formatScore(detail.settings.assessment_max_score, locale),
      })
    }

    if (Object.keys(nextErrors).length > 0) {
      setFormErrors(nextErrors)
      return
    }

    try {
      if (editingRow.submission_id !== undefined && parsedSub.ok) {
        await overrideSubmissionGrade.mutateAsync({
          submissionId: editingRow.submission_id,
          input: {
            override_grade: parsedSub.value,
            teacher_feedback: feedbackInput.trim() === '' ? null : feedbackInput.trim(),
          },
        })
      }
      if (editingRow.allocations_total > 0 && parsedAss.ok) {
        await overrideAssessmentGrade.mutateAsync({
          reviewerId: editingRow.user.id,
          input: { override_grade: parsedAss.value },
        })
      }
      setEditingRow(null)
      setStatusNotice(t('activity.workshop.overrideSavedNotice'))
    } catch (cause: unknown) {
      setActionError(toFormError(cause, undefined, undefined, locale).message)
    }
  }

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.workshop.loadingGrades')}
      </p>
    )
  }

  const report = query.data
  const savingOverride =
    overrideSubmissionGrade.isPending || overrideAssessmentGrade.isPending

  return (
    <div className="space-y-5">
      <section className="rounded-md border border-border bg-surface p-5 shadow-card space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="font-display text-lg font-medium text-text">
              {t('activity.workshop.gradingHeading')}
            </h2>
            <p className="mt-1 text-sm text-text-muted">
              {t('activity.workshop.gradingDesc', {
                subMax: formatScore(report.submission_max_score, locale),
                assMax: formatScore(report.assessment_max_score, locale),
              })}
            </p>
            {report.calculated_at !== undefined && (
              <p className="mt-1 text-xs text-text-muted">
                {t('activity.workshop.lastCalculated', {
                  date: formatDateTime(report.calculated_at, locale),
                })}
              </p>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              variant="primary"
              loading={calculateGrades.isPending}
              disabled={!canCalculate}
              title={!canCalculate ? t('activity.workshop.errCalculatePhase') : undefined}
              onClick={() => void handleCalculate()}
            >
              <Calculator className="h-4 w-4" aria-hidden="true" />
              <span>{t('activity.workshop.calculateGradesBtn')}</span>
            </Button>
            <Button
              size="sm"
              variant="secondary"
              loading={exporting}
              onClick={() => void handleExport()}
            >
              <Download className="h-4 w-4" aria-hidden="true" />
              <span>
                {exporting
                  ? t('activity.workshop.exportingCsv')
                  : t('activity.workshop.exportCsvBtn')}
              </span>
            </Button>
          </div>
        </div>

        {!canCalculate && (
          <p className="text-xs text-text-muted">{t('activity.workshop.calculatePhaseHint')}</p>
        )}
        {actionError !== null && <ErrorNotice message={actionError} />}
        {statusNotice !== null && (
          <div
            role="status"
            className="rounded-sm border border-border bg-success-soft px-3.5 py-2.5 text-sm text-success-foreground"
          >
            {statusNotice}
          </div>
        )}

        {editingRow !== null && (
          <form
            onSubmit={(event) => void handleSaveOverrides(event)}
            className="space-y-4 border-t border-border pt-4"
          >
            <div className="flex items-center justify-between gap-2">
              <h3 className="text-sm font-semibold text-text">
                {t('activity.workshop.overrideHeading', { student: editingRow.user.full_name })}
              </h3>
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              {editingRow.submission_id !== undefined && (
                <Input
                  label={t('activity.workshop.overrideSubmissionLabel', {
                    max: formatScore(report.submission_max_score, locale),
                  })}
                  name="override_submission"
                  inputMode="decimal"
                  mono
                  value={subOverrideInput}
                  onChange={(event) => setSubOverrideInput(event.target.value)}
                  hint={t('activity.workshop.overrideBlankHint')}
                  error={formErrors['override_submission']}
                />
              )}
              {editingRow.allocations_total > 0 && (
                <Input
                  label={t('activity.workshop.overrideAssessmentLabel', {
                    max: formatScore(report.assessment_max_score, locale),
                  })}
                  name="override_assessment"
                  inputMode="decimal"
                  mono
                  value={assOverrideInput}
                  onChange={(event) => setAssOverrideInput(event.target.value)}
                  hint={t('activity.workshop.overrideBlankHint')}
                  error={formErrors['override_assessment']}
                />
              )}
            </div>
            {editingRow.submission_id !== undefined && (
              <Textarea
                label={t('activity.workshop.teacherFeedbackLabel')}
                name="teacher_feedback"
                rows={3}
                value={feedbackInput}
                onChange={(event) => setFeedbackInput(event.target.value)}
                maxLength={20000}
              />
            )}
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={() => setEditingRow(null)}
              >
                {t('common.cancel')}
              </Button>
              <Button type="submit" variant="primary" size="sm" loading={savingOverride}>
                {t('common.saveChanges')}
              </Button>
            </div>
          </form>
        )}

        <div className="border-t border-border pt-3">
          {report.rows.length === 0 ? (
            <p className="py-4 text-sm text-text-muted">{t('activity.workshop.gradesEmpty')}</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-start text-sm">
                <thead>
                  <tr className="border-b border-border text-xs font-medium text-text-muted">
                    <th className="py-2 pe-3 text-start">{t('activity.workshop.colParticipant')}</th>
                    <th className="py-2 pe-3 text-start">{t('activity.workshop.colSubmission')}</th>
                    <th className="py-2 pe-3 text-end">
                      {t('activity.workshop.colSubmissionGrade', {
                        max: formatScore(report.submission_max_score, locale),
                      })}
                    </th>
                    <th className="py-2 pe-3 text-end">
                      {t('activity.workshop.colAssessmentProgress')}
                    </th>
                    <th className="py-2 pe-3 text-end">
                      {t('activity.workshop.colAssessmentGrade', {
                        max: formatScore(report.assessment_max_score, locale),
                      })}
                    </th>
                    <th className="py-2 text-end">{t('grading.colActions')}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {report.rows.map((row) => (
                    <tr key={row.user.id}>
                      <td className="py-2.5 pe-3">
                        <div className="font-medium text-text">{row.user.full_name}</div>
                        {row.teacher_feedback !== undefined && row.teacher_feedback !== '' && (
                          <p className="mt-0.5 max-w-xs truncate text-xs text-text-muted">
                            {row.teacher_feedback}
                          </p>
                        )}
                      </td>
                      <td className="py-2.5 pe-3 text-text-muted">
                        {row.submission_title ?? '—'}
                      </td>
                      <td className="py-2.5 pe-3 text-end font-mono tabular-nums text-text">
                        {row.effective_submission_grade !== undefined
                          ? formatScore(row.effective_submission_grade, locale)
                          : '—'}
                        {row.override_submission_grade !== undefined && (
                          <span className="ms-1.5 text-xs text-accent-foreground">
                            ({t('activity.workshop.overriddenShort')})
                          </span>
                        )}
                      </td>
                      <td className="py-2.5 pe-3 text-end font-mono tabular-nums text-text-muted">
                        {row.allocations_completed}/{row.allocations_total}
                      </td>
                      <td className="py-2.5 pe-3 text-end font-mono tabular-nums text-text">
                        {row.effective_assessment_grade !== undefined
                          ? formatScore(row.effective_assessment_grade, locale)
                          : '—'}
                        {row.override_assessment_grade !== undefined && (
                          <span className="ms-1.5 text-xs text-accent-foreground">
                            ({t('activity.workshop.overriddenShort')})
                          </span>
                        )}
                      </td>
                      <td className="py-2.5 text-end">
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={row.submission_id === undefined && row.allocations_total === 0}
                          onClick={() => openOverrideEditor(row)}
                        >
                          <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{t('activity.workshop.overrideBtn')}</span>
                        </Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </section>
    </div>
  )
}
