import { Download, EyeOff, MessageSquareText, SlidersHorizontal } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import type { ReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  Button,
  buttonClassName,
  cn,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { SiteLocale, TranslationKey } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { CourseGroupFilter } from '../../courses/groups/components/CourseGroupFilter.tsx'
import { useCourseGroupFilter } from '../../courses/groups/hooks.ts'
import type { CourseGroupFilterState } from '../../courses/groups/hooks.ts'
import { exportGradebook } from '../api.ts'
import { useGradebookQuery } from '../hooks/useGradebookQueries.ts'
import type { GradebookItem, GradebookMatrix, GradebookStudent, GradeEntry } from '../types.ts'
import { formatPercent, formatScore, formatWeight, saveFile } from '../utils/format.ts'
import { gradebookEntryRoute, gradebookSettingsRoute } from '../utils/routes.ts'

const CELL_FOCUS =
  'focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary'

interface Lookup {
  readonly cells: ReadonlyMap<string, GradeEntry>
  readonly categories: ReadonlyMap<string, number | undefined>
}

function ExportButton({
  courseId,
  courseCode,
  groupId,
  onError,
}: {
  readonly courseId: string
  readonly courseCode: string
  /** The export follows the group filter of the table. */
  readonly groupId: string | undefined
  readonly onError: (message: string | null) => void
}) {
  const { t, locale } = useI18n()
  const [pending, setPending] = useState(false)

  const run = async () => {
    setPending(true)
    onError(null)
    try {
      const file = await exportGradebook(courseId, groupId)
      saveFile(file.blob, file.filename ?? `gradebook-${courseCode}.csv`)
    } catch (cause: unknown) {
      onError(
        toFormError(cause, { 403: t('gradebook.teacher.exportForbidden') }, undefined, locale)
          .message,
      )
    } finally {
      setPending(false)
    }
  }

  return (
    <Button loading={pending} onClick={() => void run()}>
      <Download className="h-4 w-4" aria-hidden="true" />
      <span>{pending ? t('gradebook.teacher.exporting') : t('gradebook.teacher.exportCsv')}</span>
    </Button>
  )
}

function ItemHeader({ item }: { readonly item: GradebookItem }) {
  const { t, locale } = useI18n()

  return (
    <TableHeaderCell className="min-w-28 align-bottom text-end font-normal">
      <span title={item.title} className="line-clamp-2 font-semibold break-words text-foreground">
        {item.title}
      </span>
      <span className="mt-1 block font-mono tabular-nums">
        {t('gradebook.teacher.maxShort', { score: formatScore(item.max_score, locale) })}
      </span>
      <span className="block">
        {item.counts ? (
          <span className="font-mono tabular-nums">
            {t('gradebook.teacher.shareShort', {
              percent: formatPercent(item.nominal_weight, locale),
            })}
          </span>
        ) : (
          t('gradebook.student.notCounted')
        )}
      </span>
      {item.is_hidden && (
        <span className="flex items-center justify-end gap-1">
          <EyeOff className="h-3 w-3" aria-hidden="true" />
          {t('gradebook.teacher.hiddenShort')}
        </span>
      )}
    </TableHeaderCell>
  )
}

function buildCellLabel(
  student: GradebookStudent,
  item: GradebookItem,
  entry: GradeEntry | undefined,
  t: (key: TranslationKey, params?: Readonly<Record<string, string | number>>) => string,
  locale: SiteLocale,
) {
  const parts = [`${item.title}, ${student.user.full_name}`]
  parts.push(
    entry?.score === undefined
      ? t('gradebook.teacher.cellNotGraded')
      : t('gradebook.teacher.cellScoreOf', {
          score: formatScore(entry.score, locale),
          max: formatScore(item.max_score, locale),
        }),
  )
  if (entry?.is_overridden === true) {
    parts.push(t('gradebook.teacher.cellOverridden'))
  }
  if (entry !== undefined && entry.feedback !== '') {
    parts.push(t('gradebook.teacher.cellHasFeedback'))
  }
  return parts.join(', ')
}

function CellContent({
  entry,
  locale,
}: {
  readonly entry: GradeEntry | undefined
  readonly locale: SiteLocale
}) {
  return (
    <span className="inline-flex items-center justify-end gap-1.5">
      {entry !== undefined && entry.feedback !== '' && (
        <MessageSquareText className="h-3 w-3 text-text-muted" aria-hidden="true" />
      )}
      {entry?.score === undefined ? (
        <span className="text-text-muted">—</span>
      ) : (
        <span>{formatScore(entry.score, locale)}</span>
      )}
      <span
        aria-hidden="true"
        className={cn(
          'h-1.5 w-1.5 rounded-full',
          entry?.is_overridden === true ? 'bg-primary' : 'bg-transparent',
        )}
      />
    </span>
  )
}

function StudentRow({
  courseId,
  student,
  lookup,
  items,
  categoryIds,
  canEdit,
  returnTo,
}: {
  readonly courseId: string
  readonly student: GradebookStudent
  readonly lookup: Lookup
  readonly items: readonly GradebookItem[]
  readonly categoryIds: readonly string[]
  readonly canEdit: boolean
  /** Brings the grade page back to this tab when it closes. */
  readonly returnTo: ReturnToState
}) {
  const { t, locale } = useI18n()

  return (
    <TableRow className="group">
      <th
        scope="row"
        className="sticky start-0 z-10 min-w-48 bg-surface px-4 py-3 text-start font-normal group-hover:bg-surface-muted"
      >
        <span className="block font-medium break-words text-foreground">
          {student.user.full_name}
        </span>
        <span translate="no" className="block text-xs text-text-muted">
          {student.user.username}
        </span>
      </th>
      {items.map((item) => {
        const entry = lookup.cells.get(item.id)
        const label = buildCellLabel(student, item, entry, t, locale)
        return canEdit ? (
          <td key={item.id} className="p-0 font-mono text-xs text-foreground tabular-nums">
            <Link
              to={gradebookEntryRoute(courseId, item.id, student.user.id)}
              state={returnTo}
              aria-label={label}
              className={cn(
                'flex h-full min-h-12 w-full items-center justify-end px-4 py-3',
                'hover:shadow-[inset_0_0_0_1px_var(--color-primary)]',
                CELL_FOCUS,
              )}
            >
              <CellContent entry={entry} locale={locale} />
            </Link>
          </td>
        ) : (
          <TableCell key={item.id} mono className="text-end">
            <span className="sr-only">{label}</span>
            <span aria-hidden="true">
              <CellContent entry={entry} locale={locale} />
            </span>
          </TableCell>
        )
      })}
      {categoryIds.map((categoryId) => {
        const percent = lookup.categories.get(categoryId)
        return (
          <TableCell key={categoryId} mono className="border-s border-border text-end">
            {percent === undefined ? (
              <span className="text-text-muted">—</span>
            ) : (
              formatPercent(percent, locale)
            )}
          </TableCell>
        )
      })}
      <TableCell mono className="border-s border-border text-end font-semibold">
        {student.final_percentage === undefined ? (
          <span className="text-text-muted">—</span>
        ) : (
          formatPercent(student.final_percentage, locale)
        )}
      </TableCell>
      <TableCell className="text-center font-display text-base font-medium">
        {student.letter ?? <span className="text-text-muted">—</span>}
      </TableCell>
    </TableRow>
  )
}

function Matrix({
  courseId,
  courseCode,
  matrix,
  canEdit,
  groupFilter,
}: {
  readonly courseId: string
  readonly courseCode: string
  readonly matrix: GradebookMatrix
  readonly canEdit: boolean
  readonly groupFilter: CourseGroupFilterState
}) {
  const { t, locale, formatNumber } = useI18n()
  const returnTo = useReturnToState()
  const [exportError, setExportError] = useState<string | null>(null)

  const lookups = useMemo(
    () =>
      new Map<string, Lookup>(
        matrix.students.map((student) => [
          student.user.id,
          {
            cells: new Map(student.cells.map((cell) => [cell.item_id, cell])),
            categories: new Map(
              student.categories.map((score) => [score.category_id, score.percent]),
            ),
          },
        ]),
      ),
    [matrix.students],
  )
  // Category columns only mean something when categories decide the grade.
  const weightedCategories = matrix.weighted
    ? matrix.categories.filter((category) => category.weight > 0)
    : []
  const categoryIds = weightedCategories.map((category) => category.id)
  const columns = 1 + matrix.items.length + weightedCategories.length + 2

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <CourseGroupFilter filter={groupFilter} />
        <p className="text-sm text-text-muted">
          <span className="font-mono text-foreground tabular-nums">
            {formatNumber(matrix.students.length)}
          </span>{' '}
          {t('gradebook.teacher.summaryStudents')}{' '}
          <span className="font-mono text-foreground tabular-nums">
            {formatNumber(matrix.items.length)}
          </span>{' '}
          {t('gradebook.teacher.summaryItems')}{' '}
          {matrix.weighted
            ? t('gradebook.teacher.summaryByCategory')
            : t('gradebook.teacher.summaryByItem')}
          {t('gradebook.teacher.summaryTail')}
        </p>
        <div className="flex flex-wrap gap-2">
          {canEdit && (
            <Link
              to={gradebookSettingsRoute(courseId)}
              state={returnTo}
              className={buttonClassName('secondary')}
            >
              <SlidersHorizontal className="h-4 w-4" aria-hidden="true" />
              <span>{t('gradebook.teacher.manageSettings')}</span>
            </Link>
          )}
          <ExportButton
            courseId={courseId}
            courseCode={courseCode}
            groupId={groupFilter.groupId}
            onError={setExportError}
          />
        </div>
      </div>

      {exportError !== null && <ErrorNotice message={exportError} />}

      <Table>
        <caption className="sr-only">{t('gradebook.teacher.caption')}</caption>
        <TableHead>
          <tr>
            <TableHeaderCell className="sticky start-0 z-20 bg-surface-muted align-bottom">
              {t('gradebook.teacher.colStudent')}
            </TableHeaderCell>
            {matrix.items.map((item) => (
              <ItemHeader key={item.id} item={item} />
            ))}
            {weightedCategories.map((category) => (
              <TableHeaderCell
                key={category.id}
                className="min-w-24 border-s border-border align-bottom text-end font-normal"
              >
                <span className="block font-semibold break-words text-foreground">
                  {category.name} (%)
                </span>
                <span className="mt-1 block">
                  {t('gradebook.student.weightNote', {
                    weight: formatWeight(category.weight, locale),
                  })}
                </span>
              </TableHeaderCell>
            ))}
            <TableHeaderCell className="border-s border-border align-bottom text-end">
              {t('gradebook.teacher.colFinal')}
            </TableHeaderCell>
            <TableHeaderCell className="align-bottom text-center">
              {t('gradebook.teacher.colLetter')}
            </TableHeaderCell>
          </tr>
        </TableHead>
        <TableBody>
          {matrix.students.length === 0 ? (
            <TableEmpty colSpan={columns} message={t('gradebook.teacher.emptyStudents')} />
          ) : (
            matrix.students.map((student) => (
              <StudentRow
                key={student.user.id}
                courseId={courseId}
                student={student}
                lookup={
                  lookups.get(student.user.id) ?? { cells: new Map(), categories: new Map() }
                }
                items={matrix.items}
                categoryIds={categoryIds}
                canEdit={canEdit}
                returnTo={returnTo}
              />
            ))
          )}
        </TableBody>
      </Table>

      <div className="flex flex-wrap gap-x-6 gap-y-1 text-xs text-text-muted">
        {matrix.items.length === 0 ? (
          <p>
            {t('gradebook.teacher.emptyItemsBase')}
            {canEdit ? t('gradebook.teacher.emptyItemsManageHint') : '.'}
          </p>
        ) : (
          <>
            <p className="flex items-center gap-1.5">
              <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-primary" />
              {t('gradebook.teacher.legendOverridden')}
            </p>
            <p className="flex items-center gap-1.5">
              <MessageSquareText className="h-3 w-3" aria-hidden="true" />
              {t('gradebook.teacher.legendFeedback')}
            </p>
            <p>{t('gradebook.teacher.legendUngraded')}</p>
            {canEdit && <p>{t('gradebook.teacher.legendClickHint')}</p>}
          </>
        )}
      </div>
    </div>
  )
}

export interface TeacherGradebookProps {
  readonly courseId: string
  readonly courseCode: string
  readonly canEdit: boolean
}

export function TeacherGradebook({ courseId, courseCode, canEdit }: TeacherGradebookProps) {
  const { t, locale } = useI18n()
  const groupFilter = useCourseGroupFilter(courseId)
  const query = useGradebookQuery(courseId, groupFilter.groupId)

  if (query.data !== undefined) {
    return (
      <Matrix
        courseId={courseId}
        courseCode={courseCode}
        matrix={query.data}
        canEdit={canEdit}
        groupFilter={groupFilter}
      />
    )
  }
  if (query.isError) {
    return (
      <ErrorNotice
        message={
          toFormError(query.error, { 403: t('gradebook.teacher.forbidden') }, undefined, locale)
            .message
        }
        onRetry={() => void query.refetch()}
      />
    )
  }
  return (
    <p aria-live="polite" className="text-sm text-text-muted">
      {t('gradebook.loading')}
    </p>
  )
}
