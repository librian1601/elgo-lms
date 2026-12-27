import { ChevronDown, ChevronUp, MessageSquarePlus, Plus, X } from 'lucide-react'
import { useId, useRef, useState } from 'react'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import { Button, Checkbox, Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { moveItem } from '../feedback/guards.ts'
import {
  branchField,
  branchLimits,
  JUMP_TYPES,
  markCorrect,
  MAX_ANSWER_LENGTH,
  MAX_BRANCH_LABEL,
  newBranch,
} from '../lesson/guards.ts'
import type { LessonBranchDraft, LessonPage, LessonPageType } from '../lesson/types.ts'

type FieldErrors = Readonly<Record<string, string>>

interface BranchRowProps {
  readonly type: LessonPageType
  readonly branch: LessonBranchDraft
  readonly index: number
  readonly count: number
  readonly pages: readonly LessonPage[]
  readonly errors: FieldErrors
  readonly onChange: (changes: Partial<LessonBranchDraft>) => void
  readonly onMarkCorrect: (correct: boolean) => void
  readonly onMove: (offset: -1 | 1) => void
  readonly onRemove: () => void
}

function CorrectToggle({
  type,
  branch,
  onMarkCorrect,
}: Pick<BranchRowProps, 'type' | 'branch' | 'onMarkCorrect'>) {
  const { t } = useI18n()
  const id = useId()
  const label = t('activity.lesson.correctLabel')
  // Exactly one side of a true/false question is right.
  return type === 'true_false' ? (
    <label
      htmlFor={id}
      className="flex cursor-pointer items-center gap-2.5 text-sm font-medium text-foreground"
    >
      <input
        id={id}
        type="radio"
        name="correct_branch"
        checked={branch.isCorrect}
        onChange={() => onMarkCorrect(true)}
        className="h-4 w-4 cursor-pointer accent-primary"
      />
      <span>{label}</span>
    </label>
  ) : (
    <Checkbox
      label={label}
      checked={branch.isCorrect}
      onChange={(event) => onMarkCorrect(event.target.checked)}
    />
  )
}

function JumpFields({
  branch,
  index,
  pages,
  errors,
  onChange,
}: Pick<BranchRowProps, 'branch' | 'index' | 'pages' | 'errors' | 'onChange'>) {
  const { t } = useI18n()
  // The first page of a lesson has no other page to lead to yet.
  const jumps = JUMP_TYPES.filter(
    (jump) => jump !== 'specific_page' || pages.length > 0 || branch.jumpType === jump,
  )
  return (
    <>
      <Select
        label={t('activity.lesson.jumpLabel')}
        name={`branches[${index}].jump`}
        value={branch.jumpType}
        options={jumps.map((jump) => ({ value: jump, label: t(`activity.lesson.jump_${jump}`) }))}
        onChange={(event) => {
          const jumpType = JUMP_TYPES.find((jump) => jump === event.target.value)
          if (jumpType !== undefined) {
            onChange({ jumpType })
          }
        }}
      />
      {branch.jumpType === 'specific_page' && (
        <Select
          label={t('activity.lesson.targetLabel')}
          name={branchField(index, 'target')}
          value={branch.jumpTargetId}
          placeholder={t('activity.lesson.targetPlaceholder')}
          options={pages.map((page, position) => ({
            value: page.id,
            label: `${position + 1}. ${page.title}`,
          }))}
          onChange={(event) => onChange({ jumpTargetId: event.target.value })}
          error={errors[branchField(index, 'target')]}
          required
        />
      )}
    </>
  )
}

function BranchRow({
  type,
  branch,
  index,
  count,
  pages,
  errors,
  onChange,
  onMarkCorrect,
  onMove,
  onRemove,
}: BranchRowProps) {
  const { t } = useI18n()
  const number = index + 1
  const isQuestion = type !== 'content'
  const [showResponse, setShowResponse] = useState(branch.responseHtml !== '')
  const heading = isQuestion
    ? t('activity.lesson.answerNumber', { number })
    : t('activity.lesson.buttonNumber', { number })

  return (
    <li className="space-y-4 py-5 first:pt-2 last:pb-0">
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-sm font-semibold text-foreground">{heading}</h3>
        <div className="flex shrink-0 items-center gap-0.5">
          <Button
            variant="ghost"
            size="sm"
            disabled={index === 0}
            aria-label={t('activity.lesson.moveBranchUp', { name: heading })}
            onClick={() => onMove(-1)}
          >
            <ChevronUp className="h-4 w-4" aria-hidden="true" />
          </Button>
          <Button
            variant="ghost"
            size="sm"
            disabled={index === count - 1}
            aria-label={t('activity.lesson.moveBranchDown', { name: heading })}
            onClick={() => onMove(1)}
          >
            <ChevronDown className="h-4 w-4" aria-hidden="true" />
          </Button>
          <Button
            variant="ghost-danger"
            size="sm"
            disabled={count <= branchLimits(type).min}
            aria-label={t('activity.lesson.removeBranch', { name: heading })}
            onClick={onRemove}
          >
            <X className="h-4 w-4" aria-hidden="true" />
          </Button>
        </div>
      </div>

      {type !== 'short_text' ? (
        <Input
          label={
            isQuestion ? t('activity.lesson.choiceTextLabel') : t('activity.lesson.buttonTextLabel')
          }
          name={branchField(index, 'label')}
          value={branch.label}
          onChange={(event) => onChange({ label: event.target.value })}
          error={errors[branchField(index, 'label')]}
          maxLength={MAX_BRANCH_LABEL}
          autoComplete="off"
          required
        />
      ) : branch.anyOther ? (
        <p className="max-w-prose text-sm text-text-muted">
          <span className="font-medium text-foreground">{t('activity.lesson.anyOtherAnswer')}</span>
          {' – '}
          {t('activity.lesson.anyOtherHint')}
        </p>
      ) : (
        <Input
          label={t('activity.lesson.acceptedLabel')}
          name={branchField(index, 'answer')}
          value={branch.answerText}
          onChange={(event) => onChange({ answerText: event.target.value })}
          hint={t('activity.lesson.acceptedHint')}
          error={errors[branchField(index, 'answer')]}
          maxLength={MAX_ANSWER_LENGTH}
          autoComplete="off"
          required
        />
      )}

      {isQuestion && (
        <CorrectToggle type={type} branch={branch} onMarkCorrect={onMarkCorrect} />
      )}

      <div className="grid gap-4 sm:grid-cols-2">
        {isQuestion && (
          <Input
            label={t('activity.lesson.scoreLabel')}
            name={branchField(index, 'score')}
            inputMode="decimal"
            mono
            value={branch.score}
            onChange={(event) => onChange({ score: event.target.value })}
            error={errors[branchField(index, 'score')]}
            autoComplete="off"
          />
        )}
        <JumpFields
          branch={branch}
          index={index}
          pages={pages}
          errors={errors}
          onChange={onChange}
        />
      </div>

      {showResponse ? (
        <RichTextEditor
          label={t('activity.lesson.responseLabel')}
          value={branch.responseHtml}
          onChange={(responseHtml) => onChange({ responseHtml })}
          placeholder={t('activity.lesson.responsePlaceholder')}
          compact
        />
      ) : (
        <Button variant="ghost" size="sm" className="-ms-2.5" onClick={() => setShowResponse(true)}>
          <MessageSquarePlus className="h-4 w-4" aria-hidden="true" />
          <span>{t('activity.lesson.addResponse')}</span>
        </Button>
      )}
    </li>
  )
}

export interface LessonBranchesFieldProps {
  readonly type: LessonPageType
  readonly branches: readonly LessonBranchDraft[]
  /** Every page of the lesson, as possible targets. */
  readonly pages: readonly LessonPage[]
  readonly errors: FieldErrors
  readonly onChange: (branches: readonly LessonBranchDraft[]) => void
}

/** The buttons of a content page, or the answers of a question, and where each leads. */
export function LessonBranchesField({
  type,
  branches,
  pages,
  errors,
  onChange,
}: LessonBranchesFieldProps) {
  const { t } = useI18n()
  const nextKeyRef = useRef(0)
  const { max } = branchLimits(type)
  // The server names a branch field without saying which branch it means.
  const groupError =
    errors['branches'] ??
    errors['label'] ??
    errors['answer_text'] ??
    errors['score'] ??
    errors['jump_target_page_id'] ??
    errors['response_html']

  const add = (changes: Partial<LessonBranchDraft> = {}) => {
    nextKeyRef.current += 1
    onChange([...branches, { ...newBranch(`new-${nextKeyRef.current}`, type), ...changes }])
  }
  const move = (index: number, offset: -1 | 1) => {
    const next = moveItem(branches, index, offset)
    if (next !== null) {
      onChange(next)
    }
  }

  return (
    <fieldset className="space-y-3 border-t border-border pt-5">
      <legend className="float-start text-sm font-semibold text-foreground">
        {type === 'content'
          ? t('activity.lesson.buttonsLegend')
          : t('activity.lesson.answersLegend')}
      </legend>
      <p className="clear-both max-w-prose text-xs text-text-muted">
        {t(`activity.lesson.branchesHint_${type}`)}
      </p>

      {groupError !== undefined && (
        <p role="alert" data-form-error="" className="text-xs font-medium text-danger">
          {groupError}
        </p>
      )}

      {branches.length > 0 && (
        <ul className="divide-y divide-border">
          {branches.map((branch, index) => (
            <BranchRow
              key={branch.key}
              type={type}
              branch={branch}
              index={index}
              count={branches.length}
              pages={pages}
              errors={errors}
              onChange={(changes) =>
                onChange(
                  branches.map((item) =>
                    item.key === branch.key ? { ...item, ...changes } : item,
                  ),
                )
              }
              onMarkCorrect={(correct) =>
                onChange(markCorrect(branches, branch.key, correct, type === 'true_false'))
              }
              onMove={(offset) => move(index, offset)}
              onRemove={() => onChange(branches.filter((item) => item.key !== branch.key))}
            />
          ))}
        </ul>
      )}

      {branches.length < max && (
        <div className="flex flex-wrap gap-2 pt-1">
          <Button size="sm" onClick={() => add()}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>
              {type === 'content'
                ? t('activity.lesson.addButton')
                : t('activity.lesson.addAnswer')}
            </span>
          </Button>
          {type === 'short_text' && !branches.some((branch) => branch.anyOther) && (
            <Button size="sm" onClick={() => add({ anyOther: true })}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              <span>{t('activity.lesson.addAnyOther')}</span>
            </Button>
          )}
        </div>
      )}
    </fieldset>
  )
}
