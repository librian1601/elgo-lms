import { StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { progressOf, summarizeScore } from '../h5p/h5pLogic.ts'
import type { H5pProgress } from '../h5p/h5pLogic.ts'
import type { H5pResult } from '../h5p/types.ts'
import { formatScore } from '../utils/format.ts'

const TONES: Readonly<Record<H5pProgress, StatusTone>> = {
  passed: 'success',
  failed: 'danger',
  completed: 'success',
  in_progress: 'warning',
  not_started: 'neutral',
}

/** Where a participant stands with the content. */
export function H5pProgressStatus({ result }: { readonly result: H5pResult | null }) {
  const { t } = useI18n()
  const progress = progressOf(result)
  return <StatusIndicator label={t(`activity.h5p.progress_${progress}`)} tone={TONES[progress]} />
}

/** The best score, such as "7 / 10 (70%)", or a dash while there is none. */
export function H5pScore({ result }: { readonly result: H5pResult | null }) {
  const { locale, formatNumber } = useI18n()
  const score = summarizeScore(result)
  if (score === null) {
    return '–'
  }
  const { points, percent } = score
  const share = percent === null ? null : `${formatNumber(percent)}%`
  if (points === null) {
    return share
  }
  const raw = formatScore(points.raw, locale)
  const shown = points.max === null ? raw : `${raw} / ${formatScore(points.max, locale)}`
  return share === null ? shown : `${shown} (${share})`
}
