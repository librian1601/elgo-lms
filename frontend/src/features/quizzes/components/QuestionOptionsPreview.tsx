import { cn } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import type { QuestionOption } from '../types.ts'
import { optionLetter } from '../utils/format.ts'

export interface QuestionOptionsPreviewProps {
  readonly options: readonly QuestionOption[]
  readonly correctIds?: ReadonlySet<string>
  readonly className?: string
}

/**
 * Compact, sanitized option preview for MCQ and multi-select questions in
 * question bank tables, quiz editors, and import previews. Supports both plain
 * text options and sanitized HTML options containing inline course media images.
 */
export function QuestionOptionsPreview({
  options,
  correctIds,
  className,
}: QuestionOptionsPreviewProps) {
  const { t } = useI18n()
  if (options.length === 0) {
    return null
  }
  return (
    <ol
      aria-label={t('quiz.bank.optionsPreviewAria')}
      className={cn('mt-2 flex flex-wrap gap-x-4 gap-y-1.5', className)}
    >
      {options.map((option, index) => {
        const isCorrect = correctIds?.has(option.id) ?? false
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
          </li>
        )
      })}
    </ol>
  )
}
