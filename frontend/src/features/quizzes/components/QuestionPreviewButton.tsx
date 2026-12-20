import { Glasses, Plus } from 'lucide-react'
import { Button, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { previewQuestionRoute } from '../utils/routes.ts'

export interface QuestionPreviewButtonProps {
  readonly courseId: string
  readonly questionId: string
  readonly className?: string
}

/**
 * Compact icon button (glasses + plus glyph) that opens a single question's
 * exam-style preview in a new browser tab/window without disrupting dialogs.
 */
export function QuestionPreviewButton({
  courseId,
  questionId,
  className,
}: QuestionPreviewButtonProps) {
  const { t } = useI18n()
  const label = t('quiz.questionPreview.openButtonAria')

  const openPreview = () => {
    const url = previewQuestionRoute(courseId, questionId)
    window.open(url, '_blank', 'noopener,noreferrer')
  }

  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      aria-label={label}
      title={label}
      className={cn('shrink-0 px-2 text-text-muted hover:text-foreground', className)}
      onClick={(event) => {
        event.stopPropagation()
        openPreview()
      }}
    >
      <span className="relative inline-flex items-center justify-center">
        <Glasses className="h-4 w-4" aria-hidden="true" />
        <Plus className="absolute -top-1 -end-1.5 h-2.5 w-2.5 stroke-[2.75]" aria-hidden="true" />
      </span>
    </Button>
  )
}
