import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import {
  Button,
  Input,
  Select,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { formatScore } from '../../activities/utils/format.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import {
  usePageParam,
  useSearchParamInput,
  useUpdateParams,
} from '../../courses/hooks/useUrlState.ts'
import { formatDate, toFormError } from '../../courses/utils/format.ts'
import { isQuestionKind } from '../guards.ts'
import { useQuestionMutations, useQuestionsQuery } from '../hooks/useQuizQueries.ts'
import type { Question } from '../types.ts'
import { QUESTION_KIND_LABELS } from '../utils/format.ts'
import { QuestionDialog } from './QuestionDialog.tsx'

const PAGE_SIZE = 20

const KIND_FILTER_OPTIONS = [
  { value: '', label: 'Semua jenis' },
  ...Object.entries(QUESTION_KIND_LABELS).map(([value, label]) => ({ value, label })),
]

/** The question bank of a course: every question its quizzes can use. */
export function QuestionBankPanel({ courseId }: { readonly courseId: string }) {
  const [params] = useSearchParams()
  const update = useUpdateParams()
  const [page, setPage] = usePageParam()
  const search = useSearchParamInput('search')
  const tag = useSearchParamInput('tag')
  const rawKind = params.get('kind')
  const kind = isQuestionKind(rawKind) ? rawKind : undefined
  const query = useQuestionsQuery(courseId, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
    ...(kind !== undefined ? { kind } : {}),
    ...(tag.committed.trim() !== '' ? { tag: tag.committed.trim() } : {}),
    ...(search.committed.trim() !== '' ? { search: search.committed.trim() } : {}),
  })
  const { remove } = useQuestionMutations(courseId)
  const [editing, setEditing] = useState<Question | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Question | null>(null)
  const items = query.data?.items ?? []
  const filtered = kind !== undefined || tag.committed !== '' || search.committed !== ''

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="font-display text-xl font-semibold text-foreground">Bank Soal</h2>
          <p className="text-sm text-text-muted tabular-nums">
            {query.data !== undefined ? `${query.data.total} soal` : ''}
          </p>
        </div>
        <Button variant="primary" onClick={() => setEditing('new')}>
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>Tambah Soal</span>
        </Button>
      </div>

      <div role="search" className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_12rem_12rem]">
        <Input
          aria-label="Cari teks soal"
          name="search"
          type="search"
          placeholder="Cari teks soal…"
          value={search.input}
          onChange={(event) => search.onChange(event.target.value)}
          autoComplete="off"
          maxLength={200}
        />
        <Select
          aria-label="Saring jenis soal"
          name="kind"
          value={kind ?? ''}
          options={KIND_FILTER_OPTIONS}
          onChange={(event) => update({ kind: event.target.value, page: null })}
        />
        <Input
          aria-label="Saring tag"
          name="tag"
          placeholder="Tag, misalnya uts…"
          value={tag.input}
          onChange={(event) => tag.onChange(event.target.value)}
          autoComplete="off"
          spellCheck={false}
          maxLength={50}
        />
      </div>

      {query.isError && (
        <ErrorNotice
          message={
            toFormError(query.error, {
              403: 'Bank soal hanya terbuka untuk pengajar kelas ini.',
            }).message
          }
          onRetry={() => void query.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>Soal</TableHeaderCell>
            <TableHeaderCell>Jenis</TableHeaderCell>
            <TableHeaderCell className="text-right">Poin</TableHeaderCell>
            <TableHeaderCell>Diperbarui</TableHeaderCell>
            <TableHeaderCell className="text-right">Aksi</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {query.isPending ? (
            <TableEmpty colSpan={5} message="Memuat bank soal…" />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={5}
              message={
                page > 1
                  ? 'Halaman ini kosong.'
                  : filtered
                    ? 'Tidak ada soal yang cocok dengan saringan ini.'
                    : 'Bank soal masih kosong. Tambahkan soal pertama untuk dipakai di kuis.'
              }
            />
          ) : (
            items.map((question) => (
              <TableRow key={question.id}>
                <TableCell className="min-w-64">
                  <SafeContent
                    content={question.prompt}
                    format="text"
                    className="line-clamp-2 max-w-md text-sm"
                  />
                  {question.tags.length > 0 && (
                    <p className="mt-1 truncate text-xs text-text-muted" translate="no">
                      {question.tags.map((item) => `#${item}`).join(' ')}
                    </p>
                  )}
                </TableCell>
                <TableCell className="whitespace-nowrap">{QUESTION_KIND_LABELS[question.kind]}</TableCell>
                <TableCell mono className="text-right">
                  {formatScore(question.default_points)}
                </TableCell>
                <TableCell mono className="whitespace-nowrap text-text-muted">
                  {formatDate(question.updated_at)}
                </TableCell>
                <TableCell className="text-right whitespace-nowrap">
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label="Edit soal"
                    title="Edit soal"
                    onClick={() => setEditing(question)}
                  >
                    <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    aria-label="Hapus soal"
                    title="Hapus soal"
                    onClick={() => setDeleting(question)}
                  >
                    <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                </TableCell>
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>

      <Pagination
        page={page}
        pageSize={PAGE_SIZE}
        total={query.data?.total ?? 0}
        busy={query.isFetching}
        onPageChange={setPage}
      />

      {editing !== null && (
        <QuestionDialog
          courseId={courseId}
          question={editing === 'new' ? null : editing}
          onClose={() => setEditing(null)}
        />
      )}

      {deleting !== null && (
        <ConfirmDialog
          title="Hapus soal"
          confirmLabel="Hapus soal"
          pendingLabel="Menghapus…"
          errorByStatus={{ 403: 'Anda tidak berwenang mengubah bank soal kelas ini.' }}
          errorByCode={{
            question_in_use:
              'Soal ini masih dipakai sebuah kuis. Keluarkan dulu dari daftar soal kuis tersebut.',
          }}
          onConfirm={() => remove.mutateAsync(deleting.id)}
          onClose={() => setDeleting(null)}
        >
          <SafeContent content={deleting.prompt} format="text" className="line-clamp-3 text-sm" />
          <p className="text-text-muted">
            Soal disembunyikan dari bank soal. Percobaan ujian yang sudah memakainya tetap utuh.
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}
