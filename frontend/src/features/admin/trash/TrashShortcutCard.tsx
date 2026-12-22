import { ArrowRight, Trash2 } from 'lucide-react'
import { Link } from 'react-router'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'

export const TRASH_ROUTE = '/admin/trash'

/** The entry to Trash & Storage on the Site Administration home. */
export function TrashShortcutCard() {
  const { t } = useI18n()
  return (
    <section
      aria-labelledby="trash-shortcut-heading"
      className="flex flex-col gap-4 rounded-md border border-border bg-surface p-6 shadow-card sm:flex-row sm:items-center sm:justify-between"
    >
      <div className="flex items-start gap-3">
        <span
          aria-hidden="true"
          className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-sm bg-accent-soft text-accent-foreground"
        >
          <Trash2 className="h-4 w-4" />
        </span>
        <div className="min-w-0 space-y-0.5">
          <h2
            id="trash-shortcut-heading"
            className="font-display text-lg font-medium tracking-tight text-foreground"
          >
            {t('admin.trash.shortcutTitle')}
          </h2>
          <p className="max-w-2xl text-sm text-text-muted">{t('admin.trash.shortcutBody')}</p>
        </div>
      </div>
      <Link to={TRASH_ROUTE} className={buttonClassName('secondary', 'md', 'shrink-0')}>
        <span>{t('admin.trash.shortcutAction')}</span>
        <ArrowRight className="h-4 w-4 rtl:rotate-180" aria-hidden="true" />
      </Link>
    </section>
  )
}
