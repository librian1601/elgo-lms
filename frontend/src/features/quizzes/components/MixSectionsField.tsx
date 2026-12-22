import { Info } from 'lucide-react'
import { Checkbox } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'

export interface MixSectionsFieldProps {
  readonly checked: boolean
  /** Whether the quiz shuffles its questions, which is what mixes the sub-tests. */
  readonly shuffled: boolean
  readonly disabled?: boolean
  readonly onChange: (mixed: boolean) => void
}

/** Shows the sub-tests of a quiz as one list during the exam. */
export function MixSectionsField({ checked, shuffled, disabled, onChange }: MixSectionsFieldProps) {
  const { t } = useI18n()
  return (
    <div className="space-y-2">
      <Checkbox
        label={t('quiz.sections.mixLabel')}
        hint={t('quiz.sections.mixHint')}
        name="mix_sections"
        checked={checked}
        disabled={disabled}
        onChange={(event) => onChange(event.target.checked)}
      />
      {/* Always there, so that screen readers hear the hint appear. */}
      <div role="status">
        {checked && !shuffled && (
          <p className="flex items-start gap-2 ps-6.5 text-xs text-foreground">
            <Info className="mt-0.5 h-3.5 w-3.5 shrink-0 text-text-muted" aria-hidden="true" />
            <span>{t('quiz.sections.mixNeedsShuffle')}</span>
          </p>
        )}
      </div>
    </div>
  )
}
