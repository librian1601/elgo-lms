import { StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { ScormProgress } from '../scorm/scormLogic.ts'

const TONES: Readonly<Record<ScormProgress, StatusTone>> = {
  passed: 'success',
  failed: 'danger',
  completed: 'success',
  incomplete: 'warning',
  not_attempted: 'neutral',
}

/** Where an attempt or one SCO of it stands. */
export function ScormProgressStatus({ progress }: { readonly progress: ScormProgress }) {
  const { t } = useI18n()
  return <StatusIndicator label={t(`activity.scorm.progress_${progress}`)} tone={TONES[progress]} />
}
