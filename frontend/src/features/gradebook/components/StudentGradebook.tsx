import { useMemo } from 'react'
import {
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useMyGradebookQuery } from '../hooks/useGradebookQueries.ts'
import type { StudentGradebook as Gradebook, StudentGradeCategory, StudentGradeItem } from '../types.ts'
import {
  formatDateTime,
  formatPercent,
  formatScore,
  formatWeight,
  getSourceLabel,
} from '../utils/format.ts'
import { FinalGrade } from './FinalGrade.tsx'

const COLUMNS = 5

interface Group {
  readonly key: string
  readonly category: StudentGradeCategory | null
  readonly items: readonly StudentGradeItem[]
}

/** Items under their categories in the teacher's order; the rest last. */
function groupItems(view: Gradebook): Group[] {
  const known = new Set(view.categories.map((category) => category.id))
  const byCategory = new Map<string, StudentGradeItem[]>()
  const loose: StudentGradeItem[] = []
  for (const item of view.items) {
    if (item.category_id === undefined || !known.has(item.category_id)) {
      loose.push(item)
      continue
    }
    const list = byCategory.get(item.category_id)
    if (list === undefined) {
      byCategory.set(item.category_id, [item])
    } else {
      list.push(item)
    }
  }
  const groups: Group[] = view.categories.flatMap((category) => {
    const items = byCategory.get(category.id)
    return items === undefined ? [] : [{ key: category.id, category, items }]
  })
  if (loose.length > 0) {
    groups.push({ key: 'none', category: null, items: loose })
  }
  return groups
}

function Share({ value, counted }: { readonly value: number; readonly counted: boolean }) {
  const { locale } = useI18n()
  return counted ? (
    <>{formatPercent(value, locale)}%</>
  ) : (
    <span className="text-text-muted">—</span>
  )
}

function GroupName({ name, note }: { readonly name: string; readonly note?: string }) {
  return (
    <th scope="rowgroup" className="px-4 py-2.5 text-start">
      <span className="font-display text-base font-medium text-foreground">{name}</span>
      {note !== undefined && (
        <span className="ms-3 text-xs font-normal text-text-muted">{note}</span>
      )}
    </th>
  )
}

/** A category's own figures sit in the item columns, in bold. */
function CategoryRow({ group, weighted }: { readonly group: Group; readonly weighted: boolean }) {
  const { t, locale } = useI18n()
  const category = group.category
  if (category === null) {
    // Loose items have no figures of their own; when categories weigh, they do not count.
    return (
      <tr className="bg-surface-muted">
        <GroupName
          name={t('gradebook.student.uncategorized')}
          note={weighted ? t('gradebook.student.notCounted') : undefined}
        />
        <td colSpan={COLUMNS - 1} />
      </tr>
    )
  }
  const counted = category.effective_weight > 0
  let note: string | undefined
  if (weighted) {
    note =
      category.weight === 0
        ? t('gradebook.student.notCounted')
        : t('gradebook.student.weightNote', { weight: formatWeight(category.weight, locale) })
  }
  return (
    <tr className="bg-surface-muted">
      <GroupName name={category.name} note={note} />
      <TableCell />
      <TableCell mono className="text-end font-semibold">
        {category.percent === undefined ? (
          <span className="text-text-muted">—</span>
        ) : (
          <>{formatPercent(category.percent, locale)}%</>
        )}
      </TableCell>
      <TableCell mono className="text-end font-semibold">
        <Share value={category.effective_weight} counted={counted} />
      </TableCell>
      <TableCell mono className="text-end font-semibold">
        {counted ? (
          formatPercent(category.contribution, locale)
        ) : (
          <span className="text-text-muted">—</span>
        )}
      </TableCell>
    </tr>
  )
}

function ItemRow({ item }: { readonly item: StudentGradeItem }) {
  const { t, locale } = useI18n()
  const graded = item.score !== undefined
  return (
    <TableRow>
      <TableCell className="min-w-56 align-top">
        <div className="space-y-1">
          <p className="font-medium break-words text-foreground">{item.title}</p>
          <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
            <span>{getSourceLabel(item.source_type, locale)}</span>
            {item.graded_at !== undefined && (
              <span>
                {t('gradebook.student.gradedAt')}{' '}
                <span className="tabular-nums">{formatDateTime(item.graded_at, locale)}</span>
              </span>
            )}
            {item.is_overridden && <StatusIndicator label={t('gradebook.student.overridden')} />}
            {graded && !item.counted && <span>{t('gradebook.student.notCountedCap')}</span>}
          </p>
          {item.feedback !== '' && (
            <div className="max-w-prose border-s-2 border-border pt-1 ps-3">
              <p className="text-xs text-text-muted">{t('gradebook.student.feedback')}</p>
              <p className="text-sm break-words whitespace-pre-line text-foreground">
                {item.feedback}
              </p>
            </div>
          )}
        </div>
      </TableCell>
      <TableCell mono className="text-end align-top whitespace-nowrap">
        {graded ? (
          <>
            {formatScore(item.score ?? 0, locale)}
            <span className="text-text-muted"> / {formatScore(item.max_score, locale)}</span>
          </>
        ) : (
          <span className="font-sans text-text-muted">{t('gradebook.student.notGraded')}</span>
        )}
      </TableCell>
      <TableCell mono className="text-end align-top">
        {item.percent === undefined ? (
          <span className="text-text-muted">—</span>
        ) : (
          <>{formatPercent(item.percent, locale)}%</>
        )}
      </TableCell>
      <TableCell mono className="text-end align-top">
        <Share value={item.effective_weight} counted={item.counted} />
      </TableCell>
      <TableCell mono className="text-end align-top">
        {item.counted ? (
          formatPercent(item.contribution, locale)
        ) : (
          <span className="text-text-muted">—</span>
        )}
      </TableCell>
    </TableRow>
  )
}

function Breakdown({ view }: { readonly view: Gradebook }) {
  const { t, locale, formatNumber } = useI18n()
  const groups = useMemo(() => groupItems(view), [view])
  const graded = view.items.filter((item) => item.score !== undefined).length

  return (
    <div className="space-y-8">
      <div className="space-y-3 rounded-md border border-border bg-surface p-6 shadow-card">
        <FinalGrade percentage={view.final_percentage} letter={view.letter} />
        <p className="max-w-prose text-sm text-text-muted">
          {view.weighted
            ? t('gradebook.student.formulaCategory')
            : t('gradebook.student.formulaItem')}{' '}
          {t('gradebook.student.ungradedNote')}{' '}
          {t('gradebook.student.gradedRatio', {
            graded: formatNumber(graded),
            total: formatNumber(view.items.length),
          })}
        </p>
      </div>

      {view.items.length === 0 ? (
        <p className="text-sm text-text-muted">{t('gradebook.student.empty')}</p>
      ) : (
        <div className="space-y-3">
          <Table>
            <caption className="sr-only">{t('gradebook.student.caption')}</caption>
            <TableHead>
              <tr>
                <TableHeaderCell>{t('gradebook.student.colItem')}</TableHeaderCell>
                <TableHeaderCell className="text-end">
                  {t('gradebook.student.colScore')}
                </TableHeaderCell>
                <TableHeaderCell className="text-end">
                  {t('gradebook.student.colPercent')}
                </TableHeaderCell>
                <TableHeaderCell className="text-end">
                  {t('gradebook.student.colWeight')}
                </TableHeaderCell>
                <TableHeaderCell className="text-end">
                  {t('gradebook.student.colContribution')}
                </TableHeaderCell>
              </tr>
            </TableHead>
            {groups.map((group) => (
              <TableBody key={group.key}>
                {(view.weighted || view.categories.length > 0) && (
                  <CategoryRow group={group} weighted={view.weighted} />
                )}
                {group.items.map((item) => (
                  <ItemRow key={item.id} item={item} />
                ))}
              </TableBody>
            ))}
            <tfoot className="border-t border-border bg-surface">
              <tr>
                <th
                  scope="row"
                  colSpan={COLUMNS - 1}
                  className="px-4 py-3 text-end text-sm font-semibold text-foreground"
                >
                  {t('gradebook.finalGrade')}
                </th>
                <TableCell mono className="text-end font-semibold">
                  {view.final_percentage === undefined
                    ? '—'
                    : formatPercent(view.final_percentage, locale)}
                </TableCell>
              </tr>
            </tfoot>
          </Table>
          <p className="max-w-prose text-xs text-text-muted">{t('gradebook.student.footnote')}</p>
        </div>
      )}
    </div>
  )
}

export function StudentGradebook({ courseId }: { readonly courseId: string }) {
  const { t, locale } = useI18n()
  const query = useMyGradebookQuery(courseId)

  if (query.data !== undefined) {
    return <Breakdown view={query.data} />
  }
  if (query.isError) {
    return (
      <ErrorNotice
        message={
          toFormError(
            query.error,
            {
              403: t('gradebook.student.err403'),
              404: t('gradebook.student.err404'),
            },
            undefined,
            locale,
          ).message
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
