import { useState } from 'react'
import { useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { useGradebookQuery, useSetEntryMutation } from '../hooks/useGradebookQueries.ts'
import type { GradebookItem, GradebookMatrix, GradeEntry, Participant } from '../types.ts'
import {
  formatDateTime,
  formatScore,
  getSourceLabel,
  invalidField,
  MAX_FEEDBACK_LENGTH,
  parseHundredths,
} from '../utils/format.ts'
import { gradebookRoute } from '../utils/routes.ts'

/** The cell being graded, as read when the page opened. */
interface Cell {
  readonly item: GradebookItem
  readonly student: Participant
  readonly entry: GradeEntry | undefined
}

function findCell(matrix: GradebookMatrix, itemId: string, studentId: string): Cell | null {
  const item = matrix.items.find((candidate) => candidate.id === itemId)
  const student = matrix.students.find((candidate) => candidate.user.id === studentId)
  if (item === undefined || student === undefined) {
    return null
  }
  return {
    item,
    student: student.user,
    entry: student.cells.find((cell) => cell.item_id === itemId),
  }
}

function entryTitle(item: GradebookItem): 'gradebook.entry.titleManual' | 'gradebook.entry.titleOverride' {
  return item.source_type === 'manual' ? 'gradebook.entry.titleManual' : 'gradebook.entry.titleOverride'
}

/** Who and what is graded, and what the source activity gave. */
function CellDetails({ cell }: { readonly cell: Cell }) {
  const { t, locale } = useI18n()
  const { item, student, entry } = cell
  const maxScoreText = formatScore(item.max_score, locale)

  return (
    <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-2 text-sm">
      <dt className="text-text-muted">{t('gradebook.teacher.colStudent')}</dt>
      <dd className="min-w-0 break-words text-foreground">
        <span className="font-medium">{student.full_name}</span>
        <span translate="no" className="ms-2 text-xs text-text-muted">
          {student.username}
        </span>
      </dd>
      <dt className="text-text-muted">{t('gradebook.student.colItem')}</dt>
      <dd className="min-w-0 break-words text-foreground">
        {item.title}
        <span className="text-text-muted"> · {getSourceLabel(item.source_type, locale)}</span>
      </dd>
      <dt className="text-text-muted">{t('gradebook.settings.maxScoreLabel')}</dt>
      <dd className="font-mono text-foreground tabular-nums">{maxScoreText}</dd>
      {item.source_type !== 'manual' && (
        <>
          <dt className="text-text-muted">
            {t('gradebook.entry.sourceScoreLabel', {
              source: getSourceLabel(item.source_type, locale).toLowerCase(),
            })}
          </dt>
          <dd className="font-mono text-foreground tabular-nums">
            {entry?.raw_score === undefined ? (
              <span className="font-sans text-text-muted">{t('gradebook.student.notGraded')}</span>
            ) : (
              <>
                {formatScore(entry.raw_score, locale)}
                <span className="text-text-muted"> / {maxScoreText}</span>
              </>
            )}
          </dd>
        </>
      )}
      {entry?.graded_at !== undefined && (
        <>
          <dt className="text-text-muted">{t('gradebook.student.gradedAt')}</dt>
          <dd className="text-foreground tabular-nums">{formatDateTime(entry.graded_at, locale)}</dd>
        </>
      )}
      {entry?.overridden_at !== undefined && (
        <>
          <dt className="text-text-muted">{t('gradebook.entry.overriddenAt')}</dt>
          <dd className="text-foreground tabular-nums">
            {formatDateTime(entry.overridden_at, locale)}
          </dd>
        </>
      )}
    </dl>
  )
}

interface EntryFormProps {
  readonly courseId: string
  readonly cell: Cell
  readonly breadcrumbs: readonly FormPageCrumb[]
}

/** Sets or clears a teacher's grade for one cell, with its feedback. */
function EntryForm({ courseId, cell, breadcrumbs }: EntryFormProps) {
  const { t, locale } = useI18n()
  const save = useSetEntryMutation(courseId)
  const { item, student, entry } = cell
  const manual = item.source_type === 'manual'
  const [initialScore] = useState(
    entry?.override_score === undefined ? '' : String(entry.override_score),
  )
  const [initialFeedback] = useState(entry?.feedback ?? '')
  const [score, setScore] = useState(initialScore)
  const [feedback, setFeedback] = useState(initialFeedback)
  const maxScoreText = formatScore(item.max_score, locale)
  const range = `0–${maxScoreText}`
  const target = gradebookRoute(courseId)

  const submit = async (): Promise<string> => {
    let overrideScore: number | null = null
    if (score.trim() !== '') {
      overrideScore = parseHundredths(score)
      if (overrideScore === null || overrideScore > item.max_score) {
        throw invalidField(
          'override_score',
          t('gradebook.entry.scoreRangeError', { max: maxScoreText }),
        )
      }
    }
    await save.mutateAsync({
      itemId: item.id,
      userId: student.id,
      body: { override_score: overrideScore, feedback },
    })
    return target
  }

  return (
    <FormPage
      title={t(entryTitle(item))}
      description={t('gradebook.entry.desc', { item: item.title, student: student.full_name })}
      breadcrumbs={breadcrumbs}
      fallbackPath={target}
      isDirty={score !== initialScore || feedback !== initialFeedback}
      submitLabel={t('common.save')}
      errorByStatus={{
        403: t('gradebook.entry.forbidden'),
        404: t('gradebook.entry.notFound'),
      }}
      onSubmit={submit}
    >
      {(fields) => (
        <>
          <CellDetails cell={cell} />
          <div className="space-y-5 border-t border-border pt-5">
            <div className="sm:w-64">
              <Input
                label={
                  manual
                    ? t('gradebook.entry.scoreLabelManual', { range })
                    : t('gradebook.entry.scoreLabelOverride', { range })
                }
                hint={manual ? t('gradebook.entry.hintManual') : t('gradebook.entry.hintOverride')}
                name="override_score"
                inputMode="decimal"
                mono
                autoComplete="off"
                value={score}
                onChange={(event) => setScore(event.target.value)}
                error={fields['override_score']}
              />
            </div>
            <Textarea
              label={t('grading.feedbackLabel')}
              name="feedback"
              rows={8}
              maxLength={MAX_FEEDBACK_LENGTH}
              value={feedback}
              onChange={(event) => setFeedback(event.target.value)}
              error={fields['feedback']}
            />
          </div>
        </>
      )}
    </FormPage>
  )
}

/**
 * There is no read of a single grade, so the cell comes from the course's
 * gradebook, read after the page opened so that an old cached grade is never
 * saved back. Later refetches, failed ones included, leave the open form alone.
 */
function EntryEditor({
  courseId,
  itemId,
  studentId,
  crumbs,
}: {
  readonly courseId: string
  readonly itemId: string
  readonly studentId: string
  readonly crumbs: readonly FormPageCrumb[]
}) {
  const { t } = useI18n()
  const query = useGradebookQuery(courseId)
  const [cell, setCell] = useState<Cell | 'missing' | null>(null)

  if (cell === null && query.isFetchedAfterMount && !query.isError && query.data !== undefined) {
    setCell(findCell(query.data, itemId, studentId) ?? 'missing')
  }

  if (cell !== null && cell !== 'missing') {
    return (
      <EntryForm
        courseId={courseId}
        cell={cell}
        breadcrumbs={[...crumbs, { label: cell.student.full_name }]}
      />
    )
  }

  const title = t('gradebook.entry.titleOverride')
  return (
    <FormPageUnavailable
      title={title}
      breadcrumbs={[...crumbs, { label: title }]}
      fallbackPath={gradebookRoute(courseId)}
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('gradebook.loading')}
      forbidden={{ title: t('formPage.forbiddenTitle'), body: t('gradebook.entry.forbidden') }}
      message={
        cell === 'missing'
          ? { title: t('formPage.notFoundTitle'), body: t('gradebook.entry.notFound') }
          : undefined
      }
    />
  )
}

/** One student's grade for one item: /courses/:courseId/gradebook/entries/:itemId/:studentId. */
export function GradebookEntryPage() {
  const { t } = useI18n()
  const { courseId = '', itemId = '', studentId = '' } = useParams()
  const access = useTeachingCourse(courseId, 'gradebook:edit', t('gradebook.entry.forbidden'))

  if (access.unavailable !== undefined) {
    const title = t('gradebook.entry.titleOverride')
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={gradebookRoute(courseId)}
        {...access.unavailable}
      />
    )
  }

  const crumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: t('gradebook.heading'), to: gradebookRoute(courseId) },
  ]

  // Keyed so that a grade never carries over between cells.
  return (
    <EntryEditor
      key={`${itemId}/${studentId}`}
      courseId={courseId}
      itemId={itemId}
      studentId={studentId}
      crumbs={crumbs}
    />
  )
}
