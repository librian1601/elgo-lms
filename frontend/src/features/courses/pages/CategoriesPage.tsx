import { Plus } from 'lucide-react'
import { useMemo, useState } from 'react'
import {
  Button,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { CategoryDialog } from '../components/CategoryDialog.tsx'
import { ConfirmDialog } from '../components/ConfirmDialog.tsx'
import { ErrorNotice } from '../components/Feedback.tsx'
import { useCategoriesQuery, useCategoryMutations } from '../hooks/useCourseQueries.ts'
import type { Category } from '../types.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import { toFormError } from '../utils/format.ts'

export function CategoriesPage() {
  const categoriesQuery = useCategoriesQuery(true)
  const { remove } = useCategoryMutations()
  // 'new' creates; a category edits it.
  const [editing, setEditing] = useState<Category | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Category | null>(null)
  const nodes = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
        <div className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            Kategori
          </h1>
          <p className="text-sm text-text-muted">
            Susun kelas dalam pohon fakultas, program studi, atau mata pelajaran.
          </p>
        </div>
        <Button variant="primary" onClick={() => setEditing('new')}>
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>Buat kategori</span>
        </Button>
      </header>

      {categoriesQuery.isError && (
        <ErrorNotice
          message={toFormError(categoriesQuery.error).message}
          onRetry={() => void categoriesQuery.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>Nama</TableHeaderCell>
            <TableHeaderCell>Slug</TableHeaderCell>
            <TableHeaderCell>Urutan</TableHeaderCell>
            <TableHeaderCell>Visibilitas</TableHeaderCell>
            <TableHeaderCell className="text-right">Aksi</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {categoriesQuery.isPending ? (
            <TableEmpty colSpan={5} message="Memuat kategori…" />
          ) : nodes.length === 0 ? (
            <TableEmpty
              colSpan={5}
              message="Belum ada kategori. Buat satu agar kelas punya tempat."
            />
          ) : (
            nodes.map(({ category, depth, path, hidden }) => (
              <TableRow key={category.id}>
                <TableCell>
                  <span
                    className="block min-w-40 break-words"
                    style={{ paddingInlineStart: `${depth * 1.25}rem` }}
                    title={path}
                  >
                    <span className={depth === 0 ? 'font-semibold' : 'font-medium'}>
                      {category.name}
                    </span>
                    {depth > 0 && <span className="sr-only">, jalur {path}</span>}
                  </span>
                </TableCell>
                <TableCell className="text-text-muted">
                  <span translate="no">{category.slug}</span>
                </TableCell>
                <TableCell className="text-text-muted tabular-nums">
                  {category.sort_order}
                </TableCell>
                <TableCell>
                  <StatusIndicator
                    label={
                      !hidden ? 'Tampil' : category.is_visible ? 'Ikut tersembunyi' : 'Tersembunyi'
                    }
                    tone={hidden ? 'neutral' : 'success'}
                  />
                </TableCell>
                <TableCell className="text-right whitespace-nowrap">
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => setEditing(category)}
                    aria-label={`Edit ${category.name}`}
                  >
                    Edit
                  </Button>
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    onClick={() => setDeleting(category)}
                    aria-label={`Hapus ${category.name}`}
                  >
                    Hapus
                  </Button>
                </TableCell>
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>

      {editing !== null && (
        <CategoryDialog
          category={editing === 'new' ? null : editing}
          nodes={nodes}
          onClose={() => setEditing(null)}
        />
      )}

      {deleting !== null && (
        <ConfirmDialog
          title="Hapus kategori"
          confirmLabel="Hapus kategori"
          pendingLabel="Menghapus…"
          errorByStatus={{
            403: 'Anda tidak berwenang menghapus kategori ini.',
            409: 'Kategori ini masih berisi subkategori atau kelas. Pindahkan atau hapus dulu isinya.',
          }}
          onConfirm={() => remove.mutateAsync(deleting.id)}
          onClose={() => setDeleting(null)}
        >
          <p>
            Hapus <span className="font-semibold">{deleting.name}</span>? Tindakan ini tidak dapat
            dibatalkan.
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}
