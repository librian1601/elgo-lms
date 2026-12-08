import { ChevronLeft, ChevronRight } from 'lucide-react'
import { Button } from '../../../components/ui/index.ts'

export interface PaginationProps {
  readonly page: number
  readonly pageSize: number
  readonly total: number
  readonly busy?: boolean
  readonly onPageChange: (page: number) => void
}

export function Pagination({ page, pageSize, total, busy, onPageChange }: PaginationProps) {
  const pages = Math.max(1, Math.ceil(total / pageSize))
  if (pages === 1 && page === 1) {
    return null
  }

  return (
    <nav
      aria-label="Halaman daftar"
      className="flex flex-wrap items-center justify-between gap-3 text-xs text-text-muted"
    >
      <p className="tabular-nums">
        Halaman {page} dari {pages} ({total} entri)
      </p>
      <div className="flex items-center gap-2">
        <Button
          size="sm"
          disabled={page <= 1 || busy}
          onClick={() => onPageChange(Math.min(page - 1, pages))}
        >
          <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Sebelumnya</span>
        </Button>
        <Button size="sm" disabled={page >= pages || busy} onClick={() => onPageChange(page + 1)}>
          <span>Berikutnya</span>
          <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
        </Button>
      </div>
    </nav>
  )
}
