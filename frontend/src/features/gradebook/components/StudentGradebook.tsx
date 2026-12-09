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
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useMyGradebookQuery } from '../hooks/useGradebookQueries.ts'
import type { StudentGradebook as Gradebook, StudentGradeCategory, StudentGradeItem } from '../types.ts'
import {
  formatDateTime,
  formatPercent,
  formatScore,
  formatWeight,
  SOURCE_LABELS,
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
  return counted ? <>{formatPercent(value)}%</> : <span className="text-text-muted">—</span>
}

function GroupName({ name, note }: { readonly name: string; readonly note?: string }) {
  return (
    <th scope="rowgroup" className="px-4 py-2.5 text-left">
      <span className="font-display text-base font-medium text-foreground">{name}</span>
      {note !== undefined && (
        <span className="ml-3 text-xs font-normal text-text-muted">{note}</span>
      )}
    </th>
  )
}

/** A category's own figures sit in the item columns, in bold. */
function CategoryRow({ group, weighted }: { readonly group: Group; readonly weighted: boolean }) {
  const category = group.category
  if (category === null) {
    // Loose items have no figures of their own; when categories weigh, they do not count.
    return (
      <tr className="bg-surface-muted">
        <GroupName name="Tanpa kategori" note={weighted ? 'tidak dihitung' : undefined} />
        <td colSpan={COLUMNS - 1} />
      </tr>
    )
  }
  const counted = category.effective_weight > 0
  let note: string | undefined
  if (weighted) {
    note = category.weight === 0 ? 'tidak dihitung' : `bobot ${formatWeight(category.weight)}`
  }
  return (
    <tr className="bg-surface-muted">
      <GroupName name={category.name} note={note} />
      <TableCell />
      <TableCell mono className="text-right font-semibold">
        {category.percent === undefined ? (
          <span className="text-text-muted">—</span>
        ) : (
          <>{formatPercent(category.percent)}%</>
        )}
      </TableCell>
      <TableCell mono className="text-right font-semibold">
        <Share value={category.effective_weight} counted={counted} />
      </TableCell>
      <TableCell mono className="text-right font-semibold">
        {counted ? formatPercent(category.contribution) : <span className="text-text-muted">—</span>}
      </TableCell>
    </tr>
  )
}

function ItemRow({ item }: { readonly item: StudentGradeItem }) {
  const graded = item.score !== undefined
  return (
    <TableRow>
      <TableCell className="min-w-56 align-top">
        <div className="space-y-1">
          <p className="font-medium break-words text-foreground">{item.title}</p>
          <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
            <span>{SOURCE_LABELS[item.source_type]}</span>
            {item.graded_at !== undefined && (
              <span>
                Dinilai{' '}
                <span className="font-mono tabular-nums">{formatDateTime(item.graded_at)}</span>
              </span>
            )}
            {item.is_overridden && <StatusIndicator label="Disesuaikan pengajar" />}
            {graded && !item.counted && <span>Tidak dihitung</span>}
          </p>
          {item.feedback !== '' && (
            <div className="max-w-prose border-l-2 border-border pt-1 pl-3">
              <p className="text-xs text-text-muted">Umpan balik</p>
              <p className="text-sm break-words whitespace-pre-line text-foreground">
                {item.feedback}
              </p>
            </div>
          )}
        </div>
      </TableCell>
      <TableCell mono className="text-right align-top whitespace-nowrap">
        {graded ? (
          <>
            {formatScore(item.score ?? 0)}
            <span className="text-text-muted"> / {formatScore(item.max_score)}</span>
          </>
        ) : (
          <span className="font-sans text-text-muted">Belum dinilai</span>
        )}
      </TableCell>
      <TableCell mono className="text-right align-top">
        {item.percent === undefined ? (
          <span className="text-text-muted">—</span>
        ) : (
          <>{formatPercent(item.percent)}%</>
        )}
      </TableCell>
      <TableCell mono className="text-right align-top">
        <Share value={item.effective_weight} counted={item.counted} />
      </TableCell>
      <TableCell mono className="text-right align-top">
        {item.counted ? formatPercent(item.contribution) : <span className="text-text-muted">—</span>}
      </TableCell>
    </TableRow>
  )
}

function Breakdown({ view }: { readonly view: Gradebook }) {
  const groups = useMemo(() => groupItems(view), [view])
  const graded = view.items.filter((item) => item.score !== undefined).length

  return (
    <div className="space-y-8">
      <div className="space-y-3 border-b border-border pb-6">
        <FinalGrade percentage={view.final_percentage} letter={view.letter} />
        <p className="max-w-prose text-sm text-text-muted">
          {view.weighted
            ? 'Nilai akhir adalah rata-rata berbobot kategori, dari item yang sudah dinilai.'
            : 'Nilai akhir adalah rata-rata berbobot item yang sudah dinilai.'}{' '}
          Item yang belum dinilai tidak dihitung sebagai nol.{' '}
          <span className="font-mono text-foreground tabular-nums">{graded}</span> dari{' '}
          <span className="font-mono text-foreground tabular-nums">{view.items.length}</span> item
          sudah dinilai.
        </p>
      </div>

      {view.items.length === 0 ? (
        <p className="text-sm text-text-muted">
          Belum ada nilai di kelas ini. Nilai tugas dan kuis muncul di sini setelah dinilai.
        </p>
      ) : (
        <div className="space-y-3">
          <Table>
            <caption className="sr-only">Rincian nilai per kategori dan item</caption>
            <TableHead>
              <tr>
                <TableHeaderCell>Item</TableHeaderCell>
                <TableHeaderCell className="text-right">Skor</TableHeaderCell>
                <TableHeaderCell className="text-right">Persen</TableHeaderCell>
                <TableHeaderCell className="text-right">Bobot</TableHeaderCell>
                <TableHeaderCell className="text-right">Kontribusi</TableHeaderCell>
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
                <th scope="row" colSpan={COLUMNS - 1} className="px-4 py-3 text-right text-sm font-semibold text-foreground">
                  Nilai akhir
                </th>
                <TableCell mono className="text-right font-semibold">
                  {view.final_percentage === undefined ? '—' : formatPercent(view.final_percentage)}
                </TableCell>
              </tr>
            </tfoot>
          </Table>
          <p className="max-w-prose text-xs text-text-muted">
            Bobot adalah porsi tiap nilai dalam nilai akhir, dihitung dari yang sudah dinilai.
            Kontribusi adalah poin persentase yang disumbangkannya; jumlahnya sama dengan nilai
            akhir.
          </p>
        </div>
      )}
    </div>
  )
}

export function StudentGradebook({ courseId }: { readonly courseId: string }) {
  const query = useMyGradebookQuery(courseId)

  if (query.data !== undefined) {
    return <Breakdown view={query.data} />
  }
  if (query.isError) {
    return (
      <ErrorNotice
        message={
          toFormError(query.error, {
            403: 'Nilai hanya tersedia bagi peserta aktif kelas ini.',
            404: 'Kelas tidak ditemukan.',
          }).message
        }
        onRetry={() => void query.refetch()}
      />
    )
  }
  return (
    <p aria-live="polite" className="text-sm text-text-muted">
      Memuat nilai…
    </p>
  )
}
