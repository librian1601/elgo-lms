import { cn } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import type { AttemptOption } from '../types.ts'
import { optionLetter } from '../utils/format.ts'

export interface QuestionOptionsPreviewProps {
  readonly options: readonly AttemptOption[]
  readonly correctIds?: ReadonlySet<string>
  /** The weight of each option of a weighted question, by id; the highest are marked. */
  readonly weights?: ReadonlyMap<string, number>
  readonly className?: string
}

/**
 * Compact, sanitized option preview for choice questions in question bank
 * tables, quiz editors, and import previews. Supports both plain text options
 * and sanitized HTML options containing inline course media images. A
 * weighted question shows each option's weight as quiet text.
 */
export function QuestionOptionsPreview({
  options,
  correctIds,
  weights,
  className,
}: QuestionOptionsPreviewProps) {
  const { t, formatNumber } = useI18n()
  if (options.length === 0) {
    return null
  }
  let highest = 0
  for (const weight of weights?.values() ?? []) {
    highest = Math.max(highest, weight)
  }
  return (
    <ol
      aria-label={t('quiz.bank.optionsPreviewAria')}
      className={cn('mt-2 flex flex-wrap gap-x-4 gap-y-1.5', className)}
    >
      {options.map((option, index) => {
        const weight = weights?.get(option.id)
        const isCorrect =
          (correctIds?.has(option.id) ?? false) ||
          (weight !== undefined && highest > 0 && weight >= highest)
        return (
          <li
            key={option.id}
            className={cn(
              'inline-flex max-w-full items-center gap-1.5 text-xs',
              isCorrect ? 'font-medium text-success-foreground' : 'text-text-muted',
            )}
          >
            <span
              aria-hidden="true"
              className={cn(
                'inline-flex h-5 min-w-5 shrink-0 items-center justify-center rounded-sm border px-1 font-mono text-xs',
                isCorrect
                  ? 'border-success/40 bg-success/10 text-success-foreground'
                  : 'border-border bg-surface-muted text-text-muted',
              )}
            >
              {optionLetter(index)}
            </span>
            <SafeContent
              content={option.text}
              format="markdown"
              className="min-w-0 max-w-none text-xs leading-snug [&_img]:max-h-10 [&_p]:m-0"
            />
            {weight !== undefined && (
              <span className="shrink-0 font-mono text-xs tabular-nums">
                {t('quiz.weight.points', { weight: formatNumber(weight) })}
              </span>
            )}
          </li>
        )
      })}
    </ol>
  )
}
