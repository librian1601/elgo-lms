import { Flag } from 'lucide-react'
import { Button } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'

export interface FlagToggleProps {
  /** One-based number of the question. */
  readonly number: number
  readonly flagged: boolean
  readonly disabled: boolean
  readonly onToggle: () => void
}

/** Marks a question "ragu-ragu" to look at again before submitting. */
export function FlagToggle({ number, flagged, disabled, onToggle }: FlagToggleProps) {
  const { t } = useI18n()
  return (
    <Button
      variant={flagged ? 'warning' : 'secondary'}
      aria-pressed={flagged}
      aria-label={t('exam.flag.toggleAria', { number })}
      title={flagged ? t('exam.flag.unmarkTitle') : t('exam.flag.markTitle')}
      disabled={disabled}
      onClick={onToggle}
    >
      <Flag className="h-4 w-4" fill={flagged ? 'currentColor' : 'none'} aria-hidden="true" />
      <span>{t('exam.flag.toggle')}</span>
    </Button>
  )
}
