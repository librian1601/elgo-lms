import { useState } from 'react'
import { Input, RadioGroup, Textarea } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormDialog } from '../../courses/components/FormDialog.tsx'
import { useQuestionMutations } from '../hooks/useQuizQueries.ts'
import type { Question, QuestionKind } from '../types.ts'
import { getQuestionKindHint, getQuestionKindLabel } from '../utils/format.ts'
import {
  draftFromQuestion,
  EMPTY_QUESTION_DRAFT,
  toCreateQuestion,
  toUpdateQuestion,
} from '../utils/questionDraft.ts'
import type { QuestionDraft } from '../utils/questionDraft.ts'
import { QuestionPayloadFields } from './QuestionPayloadFields.tsx'

const QUESTION_KINDS: readonly QuestionKind[] = [
  'mcq',
  'multi_select',
  'true_false',
  'short_answer',
  'essay',
]

export interface QuestionDialogProps {
  readonly courseId: string
  /** Null adds a question. */
  readonly question: Question | null
  readonly onClose: () => void
}

export function QuestionDialog({ courseId, question, onClose }: QuestionDialogProps) {
  const { t, locale } = useI18n()
  const { create, update } = useQuestionMutations(courseId)
  const [draft, setDraft] = useState<QuestionDraft>(() =>
    question === null ? EMPTY_QUESTION_DRAFT : draftFromQuestion(question),
  )
  const change = (changes: Partial<QuestionDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const kindOptions: readonly RadioOption<QuestionKind>[] = QUESTION_KINDS.map((kind) => ({
    value: kind,
    label: getQuestionKindLabel(kind, locale),
    hint: getQuestionKindHint(kind, locale),
  }))

  return (
    <FormDialog
      title={
        question === null ? t('quiz.questionDialog.createTitle') : t('quiz.questionDialog.editTitle')
      }
      description={
        question === null ? t('quiz.questionDialog.createDesc') : t('quiz.questionDialog.editDesc')
      }
      size="lg"
      closeOnBackdrop={false}
      submitLabel={
        question === null ? t('quiz.questionDialog.createSubmit') : t('common.saveChanges')
      }
      errorByStatus={{ 403: t('quiz.bank.deleteForbidden') }}
      onSubmit={async () => {
        if (question === null) {
          await create.mutateAsync(toCreateQuestion(draft, locale))
        } else {
          await update.mutateAsync({ id: question.id, body: toUpdateQuestion(draft, locale) })
        }
      }}
      onClose={onClose}
    >
      {(errors) => (
        <>
          {question === null ? (
            <RadioGroup
              legend={t('quiz.questionDialog.kindLegend')}
              name="kind"
              value={draft.kind}
              options={kindOptions}
              onChange={(kind) => change({ kind })}
            />
          ) : (
            <p className="text-sm text-text-muted">
              {t('quiz.questionDialog.kindPrefix')}{' '}
              <span className="font-medium text-foreground">
                {getQuestionKindLabel(draft.kind, locale)}
              </span>
              . {t('quiz.questionDialog.kindImmutable')}
            </p>
          )}

          <Textarea
            label={t('quiz.questionDialog.promptLabel')}
            name="prompt"
            rows={5}
            value={draft.prompt}
            onChange={(event) => change({ prompt: event.target.value })}
            error={errors['prompt']}
            maxLength={20000}
            required
          />

          <QuestionPayloadFields draft={draft} onChange={change} errors={errors} />

          <div className="grid gap-4 sm:grid-cols-[10rem_minmax(0,1fr)]">
            <Input
              label={t('quiz.questionDialog.defaultPointsLabel')}
              name="default_points"
              inputMode="decimal"
              mono
              value={draft.points}
              onChange={(event) => change({ points: event.target.value })}
              error={errors['default_points']}
              autoComplete="off"
              required
            />
            <Input
              label={t('quiz.questionDialog.tagsLabel')}
              name="tags"
              hint={t('quiz.questionDialog.tagsHint')}
              value={draft.tags}
              onChange={(event) => change({ tags: event.target.value })}
              error={errors['tags']}
              autoComplete="off"
              spellCheck={false}
            />
          </div>
        </>
      )}
    </FormDialog>
  )
}
