import { ChevronLeft, ChevronRight } from 'lucide-react'
import { Button } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'

export interface PaginationProps {
  readonly page: number
  readonly pageSize: number
  readonly total: number
  readonly busy?: boolean
  readonly onPageChange: (page: number) => void
}

export function Pagination({ page, pageSize, total, busy, onPageChange }: PaginationProps) {
  const { t, formatNumber } = useI18n()
  const pages = Math.max(1, Math.ceil(total / pageSize))
  if (pages === 1 && page === 1) {
    return null
  }

  return (
    <nav
      aria-label={t('pagination.navAria')}
      className="flex flex-wrap items-center justify-between gap-3 text-xs text-text-muted"
    >
      <p className="tabular-nums">
        {t('pagination.pageOfWithCount', {
          page: formatNumber(page),
          pages: formatNumber(pages),
          total: formatNumber(total),
        })}
      </p>
      <div className="flex items-center gap-2">
        <Button
          size="sm"
          disabled={page <= 1 || busy}
          onClick={() => onPageChange(Math.min(page - 1, pages))}
        >
          <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('common.previous')}</span>
        </Button>
        <Button size="sm" disabled={page >= pages || busy} onClick={() => onPageChange(page + 1)}>
          <span>{t('common.next')}</span>
          <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
        </Button>
      </div>
    </nav>
  )
}
