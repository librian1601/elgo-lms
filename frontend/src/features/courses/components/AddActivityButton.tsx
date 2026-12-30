import { Plus } from 'lucide-react'
import { Button } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { Section } from '../types.ts'

export interface AddActivityButtonProps {
  readonly section: Section
  /** Draws a line above, below the activities. */
  readonly divided: boolean
  readonly onAdd: () => void
}

export function AddActivityButton({ section, divided, onAdd }: AddActivityButtonProps) {
  const { t } = useI18n()
  return (
    <div className={divided ? 'border-t border-border pt-2' : undefined}>
      <Button
        variant="ghost"
        size="sm"
        className="-ms-2.5 text-primary hover:text-primary-hover"
        aria-label={t('activity.addAria', { section: section.title })}
        onClick={onAdd}
      >
        <Plus className="h-3.5 w-3.5" aria-hidden="true" />
        <span>{t('activity.addAction')}</span>
      </Button>
    </div>
  )
}
