import { Pencil, Trash2 } from 'lucide-react'
import { memo } from 'react'
import { Link } from 'react-router'
import { Button, buttonClassName } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { formatDate } from '../../courses/utils/format.ts'
import type { Question, QuestionSkipReason } from '../types.ts'
import { getQuestionKindLabel } from '../utils/format.ts'
import { correctOptionIdSet } from '../utils/questionImport.ts'
import { editQuestionRoute } from '../utils/routes.ts'
import { weightsById } from '../utils/weightedOptions.ts'
import { QuestionOptionsPreview } from './QuestionOptionsPreview.tsx'
import { QuestionPreviewButton } from './QuestionPreviewButton.tsx'

export interface QuestionBankRowProps {
  readonly courseId: string
  readonly question: Question
  readonly categoryName: string | undefined
  readonly canEdit: boolean
  readonly checked: boolean
  readonly selectDisabled: boolean
  /** Why the last bulk delete left this question in the bank. */
  readonly skipReason: QuestionSkipReason | undefined
  readonly onToggle: (questionId: string) => void
  readonly onDelete: (question: Question) => void
}

/** One question of the bank. Memoized: up to 500 are shown at once. */
export const QuestionBankRow = memo(function QuestionBankRow({
  courseId,
  question,
  categoryName,
  canEdit,
  checked,
  selectDisabled,
  skipReason,
  onToggle,
  onDelete,
}: QuestionBankRowProps) {
  const { t, locale } = useI18n()
  const options = question.payload.options ?? []

  return (
    <tr className={checked ? 'bg-primary/5' : undefined}>
      {canEdit && (
        <td className="py-3 pe-2 align-top">
          <input
            type="checkbox"
            aria-label={t('quiz.bank.selectQuestionAria')}
            checked={checked}
            disabled={selectDisabled}
            onChange={() => onToggle(question.id)}
            className="mt-0.5 h-4 w-4 cursor-pointer accent-primary disabled:cursor-not-allowed disabled:opacity-50"
          />
        </td>
      )}
      <td className="max-w-md py-3 pe-4 align-top">
        <SafeContent
          content={question.prompt}
          format="markdown"
          className="line-clamp-3 max-w-none text-sm [&_img]:max-h-16 [&_p]:m-0"
        />
        {options.length > 0 && (
          <QuestionOptionsPreview
            options={options}
            correctIds={correctOptionIdSet(question)}
            {...(question.kind === 'weighted_mcq'
              ? { weights: weightsById(question.payload.options) }
              : {})}
          />
        )}
        {(categoryName !== undefined || question.tags.length > 0) && (
          <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
            {categoryName !== undefined && (
              <span className="rounded-sm border border-border bg-surface-muted px-1.5 py-0.5 text-xs text-text-muted">
                {categoryName}
              </span>
            )}
            {question.tags.map((item) => (
              <span
                key={item}
                translate="no"
                className="rounded-sm bg-surface-muted px-1.5 py-0.5 text-xs text-text-muted"
              >
                #{item}
              </span>
            ))}
          </div>
        )}
        {skipReason !== undefined && (
          <p className="mt-1.5 text-xs text-warning-foreground">
            {skipReason === 'question_in_use'
              ? t('quiz.bank.skippedInUse')
              : t('quiz.bank.skippedRandomPool')}
          </p>
        )}
      </td>
      <td className="py-3 pe-4 align-top whitespace-nowrap text-text-muted">
        {getQuestionKindLabel(question.kind, locale)}
      </td>
      <td className="py-3 pe-4 text-end align-top font-mono whitespace-nowrap text-foreground tabular-nums">
        {formatScore(question.default_points, locale)}
      </td>
      <td className="hidden py-3 pe-4 align-top whitespace-nowrap text-text-muted tabular-nums md:table-cell">
        {formatDate(question.updated_at, locale)}
      </td>
      {canEdit && (
        <td className="py-3 text-end align-top whitespace-nowrap">
          <div className="inline-flex items-center gap-1">
            <QuestionPreviewButton courseId={courseId} questionId={question.id} />
            <Link
              to={editQuestionRoute(courseId, question.id)}
              aria-label={t('quiz.bank.editQuestion')}
              title={t('quiz.bank.editQuestion')}
              className={buttonClassName('ghost', 'sm')}
            >
              <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
            </Link>
            <Button
              variant="ghost"
              size="sm"
              className="text-danger hover:text-danger"
              aria-label={t('quiz.bank.deleteQuestion')}
              title={t('quiz.bank.deleteQuestion')}
              onClick={() => onDelete(question)}
            >
              <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
          </div>
        </td>
      )}
    </tr>
  )
})
