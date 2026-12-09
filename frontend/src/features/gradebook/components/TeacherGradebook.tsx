import { Download, EyeOff, MessageSquareText, SlidersHorizontal } from 'lucide-react'
import { useMemo, useState } from 'react'
import {
  Button,
  cn,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { exportGradebook } from '../api.ts'
import { useGradebookQuery } from '../hooks/useGradebookQueries.ts'
import type { GradebookItem, GradebookMatrix, GradebookStudent, GradeEntry } from '../types.ts'
import { formatPercent, formatScore, formatWeight, saveFile } from '../utils/format.ts'
import { EntryDialog } from './EntryDialog.tsx'
import { GradebookSettingsDialog } from './GradebookSettingsDialog.tsx'

const CELL_FOCUS =
  'focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary'

interface Lookup {
  readonly cells: ReadonlyMap<string, GradeEntry>
  readonly categories: ReadonlyMap<string, number | undefined>
}

interface Editing {
  readonly userId: string
  readonly itemId: string
}

function ExportButton({
  courseId,
  courseCode,
  onError,
}: {
  readonly courseId: string
  readonly courseCode: string
  readonly onError: (message: string | null) => void
}) {
  const [pending, setPending] = useState(false)

  const run = async () => {
    setPending(true)
    onError(null)
    try {
      const file = await exportGradebook(courseId)
      saveFile(file.blob, file.filename ?? `gradebook-${courseCode}.csv`)
    } catch (cause: unknown) {
      onError(toFormError(cause, { 403: 'Anda tidak berwenang mengekspor nilai kelas ini.' }).message)
    } finally {
      setPending(false)
    }
  }

  return (
    <Button loading={pending} onClick={() => void run()}>
      <Download className="h-4 w-4" aria-hidden="true" />
      <span>{pending ? 'Mengekspor…' : 'Ekspor CSV'}</span>
    </Button>
  )
}

function ItemHeader({ item }: { readonly item: GradebookItem }) {
  return (
    <TableHeaderCell className="min-w-28 align-bottom text-right font-normal">
      <span title={item.title} className="line-clamp-2 font-semibold break-words text-foreground">
        {item.title}
      </span>
      <span className="mt-1 block font-mono tabular-nums">maks {formatScore(item.max_score)}</span>
      <span className="block">
        {item.counts ? (
          <>
            porsi <span className="font-mono tabular-nums">{formatPercent(item.nominal_weight)}%</span>
          </>
        ) : (
          'tidak dihitung'
        )}
      </span>
      {item.is_hidden && (
        <span className="flex items-center justify-end gap-1">
          <EyeOff className="h-3 w-3" aria-hidden="true" />
          tersembunyi
        </span>
      )}
    </TableHeaderCell>
  )
}

function cellLabel(student: GradebookStudent, item: GradebookItem, entry: GradeEntry | undefined) {
  const parts = [`${item.title}, ${student.user.full_name}`]
  parts.push(
    entry?.score === undefined
      ? 'belum dinilai'
      : `${formatScore(entry.score)} dari ${formatScore(item.max_score)}`,
  )
  if (entry?.is_overridden === true) {
    parts.push('disesuaikan')
  }
  if (entry !== undefined && entry.feedback !== '') {
    parts.push('ada umpan balik')
  }
  return parts.join(', ')
}

function CellContent({ entry }: { readonly entry: GradeEntry | undefined }) {
  return (
    <span className="inline-flex items-center justify-end gap-1.5">
      {entry !== undefined && entry.feedback !== '' && (
        <MessageSquareText className="h-3 w-3 text-text-muted" aria-hidden="true" />
      )}
      {entry?.score === undefined ? (
        <span className="text-text-muted">—</span>
      ) : (
        <span>{formatScore(entry.score)}</span>
      )}
      <span
        aria-hidden="true"
        className={cn('h-1.5 w-1.5 rounded-full', entry?.is_overridden === true ? 'bg-primary' : 'bg-transparent')}
      />
    </span>
  )
}

function StudentRow({
  student,
  lookup,
  items,
  categoryIds,
  canEdit,
  onEdit,
}: {
  readonly student: GradebookStudent
  readonly lookup: Lookup
  readonly items: readonly GradebookItem[]
  readonly categoryIds: readonly string[]
  readonly canEdit: boolean
  readonly onEdit: (editing: Editing) => void
}) {
  return (
    <TableRow className="group">
      <th
        scope="row"
        className="sticky left-0 z-10 min-w-48 bg-surface px-4 py-3 text-left font-normal group-hover:bg-surface-muted"
      >
        <span className="block font-medium break-words text-foreground">{student.user.full_name}</span>
        <span translate="no" className="block font-mono text-xs text-text-muted">
          {student.user.username}
        </span>
      </th>
      {items.map((item) => {
        const entry = lookup.cells.get(item.id)
        return canEdit ? (
          <td key={item.id} className="p-0 font-mono text-xs text-foreground tabular-nums">
            <button
              type="button"
              aria-label={cellLabel(student, item, entry)}
              onClick={() => onEdit({ userId: student.user.id, itemId: item.id })}
              className={cn(
                'flex h-full min-h-12 w-full cursor-pointer items-center justify-end px-4 py-3',
                'hover:shadow-[inset_0_0_0_1px_var(--color-primary)]',
                CELL_FOCUS,
              )}
            >
              <CellContent entry={entry} />
            </button>
          </td>
        ) : (
          <TableCell key={item.id} mono className="text-right">
            <span className="sr-only">{cellLabel(student, item, entry)}</span>
            <span aria-hidden="true">
              <CellContent entry={entry} />
            </span>
          </TableCell>
        )
      })}
      {categoryIds.map((categoryId) => {
        const percent = lookup.categories.get(categoryId)
        return (
          <TableCell key={categoryId} mono className="border-l border-border text-right">
            {percent === undefined ? <span className="text-text-muted">—</span> : formatPercent(percent)}
          </TableCell>
        )
      })}
      <TableCell mono className="border-l border-border text-right font-semibold">
        {student.final_percentage === undefined ? (
          <span className="text-text-muted">—</span>
        ) : (
          formatPercent(student.final_percentage)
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
}: {
  readonly courseId: string
  readonly courseCode: string
  readonly matrix: GradebookMatrix
  readonly canEdit: boolean
}) {
  const [editing, setEditing] = useState<Editing | null>(null)
  const [settingsOpen, setSettingsOpen] = useState(false)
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

  const editedStudent =
    editing === null
      ? undefined
      : matrix.students.find((student) => student.user.id === editing.userId)
  const editedItem =
    editing === null ? undefined : matrix.items.find((item) => item.id === editing.itemId)

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <p className="text-sm text-text-muted">
          <span className="font-mono text-foreground tabular-nums">{matrix.students.length}</span>{' '}
          peserta aktif,{' '}
          <span className="font-mono text-foreground tabular-nums">{matrix.items.length}</span> item
          nilai. Nilai akhir dihitung dari bobot{' '}
          {matrix.weighted ? 'kategori' : 'item'}; item yang belum dinilai tidak dihitung.
        </p>
        <div className="flex flex-wrap gap-2">
          {canEdit && (
            <Button onClick={() => setSettingsOpen(true)}>
              <SlidersHorizontal className="h-4 w-4" aria-hidden="true" />
              <span>Atur kategori & item</span>
            </Button>
          )}
          <ExportButton courseId={courseId} courseCode={courseCode} onError={setExportError} />
        </div>
      </div>

      {exportError !== null && <ErrorNotice message={exportError} />}

      <Table>
        <caption className="sr-only">
          Matriks nilai: satu baris per peserta, satu kolom per item nilai
        </caption>
        <TableHead>
          <tr>
            <TableHeaderCell className="sticky left-0 z-20 bg-surface-muted align-bottom">
              Peserta
            </TableHeaderCell>
            {matrix.items.map((item) => (
              <ItemHeader key={item.id} item={item} />
            ))}
            {weightedCategories.map((category) => (
              <TableHeaderCell
                key={category.id}
                className="min-w-24 border-l border-border align-bottom text-right font-normal"
              >
                <span className="block font-semibold break-words text-foreground">
                  {category.name} (%)
                </span>
                <span className="mt-1 block">
                  bobot <span className="font-mono tabular-nums">{formatWeight(category.weight)}</span>
                </span>
              </TableHeaderCell>
            ))}
            <TableHeaderCell className="border-l border-border align-bottom text-right">
              Akhir (%)
            </TableHeaderCell>
            <TableHeaderCell className="align-bottom text-center">Huruf</TableHeaderCell>
          </tr>
        </TableHead>
        <TableBody>
          {matrix.students.length === 0 ? (
            <TableEmpty
              colSpan={columns}
              message="Belum ada peserta aktif. Nilai muncul di sini setelah peserta terdaftar."
            />
          ) : (
            matrix.students.map((student) => (
              <StudentRow
                key={student.user.id}
                student={student}
                lookup={
                  lookups.get(student.user.id) ?? { cells: new Map(), categories: new Map() }
                }
                items={matrix.items}
                categoryIds={categoryIds}
                canEdit={canEdit}
                onEdit={setEditing}
              />
            ))
          )}
        </TableBody>
      </Table>

      <div className="flex flex-wrap gap-x-6 gap-y-1 text-xs text-text-muted">
        {matrix.items.length === 0 ? (
          <p>
            Belum ada item nilai. Tugas dan kuis muncul di sini setelah dibuat
            {canEdit ? '; item manual dapat ditambahkan lewat Atur kategori & item.' : '.'}
          </p>
        ) : (
          <>
            <p className="flex items-center gap-1.5">
              <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-primary" />
              Disesuaikan pengajar
            </p>
            <p className="flex items-center gap-1.5">
              <MessageSquareText className="h-3 w-3" aria-hidden="true" />
              Ada umpan balik
            </p>
            <p>— Belum dinilai</p>
            {canEdit && <p>Pilih sel untuk mengubah nilai atau umpan balik.</p>}
          </>
        )}
      </div>

      {editing !== null && editedStudent !== undefined && editedItem !== undefined && (
        <EntryDialog
          courseId={courseId}
          item={editedItem}
          student={editedStudent.user}
          entry={lookups.get(editedStudent.user.id)?.cells.get(editedItem.id)}
          onClose={() => setEditing(null)}
        />
      )}
      {settingsOpen && (
        <GradebookSettingsDialog
          courseId={courseId}
          matrix={matrix}
          onClose={() => setSettingsOpen(false)}
        />
      )}
    </div>
  )
}

export interface TeacherGradebookProps {
  readonly courseId: string
  readonly courseCode: string
  readonly canEdit: boolean
}

export function TeacherGradebook({ courseId, courseCode, canEdit }: TeacherGradebookProps) {
  const query = useGradebookQuery(courseId)

  if (query.data !== undefined) {
    return (
      <Matrix courseId={courseId} courseCode={courseCode} matrix={query.data} canEdit={canEdit} />
    )
  }
  if (query.isError) {
    return (
      <ErrorNotice
        message={
          toFormError(query.error, { 403: 'Anda tidak berwenang melihat nilai kelas ini.' }).message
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
