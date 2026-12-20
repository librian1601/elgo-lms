import { useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { invalidField } from '../../activities/utils/format.ts'
import { useCompletionMutations } from '../../completion/hooks/useCompletionQueries.ts'
import {
  hasCompletionDraftChanges,
  toCompletionRuleRequest,
  validateCompletionDraft,
} from '../../completion/utils/completionLogic.ts'
import type { CompletionFormDraft } from '../../completion/utils/completionLogic.ts'
import { hasChanges } from '../../courses/utils/changes.ts'
import type { QuizDetail } from '../types.ts'
import { settingsFromQuiz, toUpdateQuiz } from '../utils/quizDraft.ts'
import type { QuizBase, QuizSettingsDraft } from '../utils/quizDraft.ts'
import { useQuizMutations } from './useQuizQueries.ts'

/** What the settings form starts from, taken once from a fresh read. */
export interface QuizSettingsInitial {
  readonly base: QuizBase
  readonly settings: QuizSettingsDraft
  readonly completion: CompletionFormDraft
}

export function quizSettingsInitial(
  quiz: QuizDetail,
  completion: CompletionFormDraft,
): QuizSettingsInitial {
  return {
    base: { title: quiz.title, summary: quiz.summary, is_visible: quiz.is_visible },
    settings: settingsFromQuiz(quiz),
    completion,
  }
}

/**
 * The state and the save of a quiz's settings form, shared by the settings
 * page and the settings tab of the quiz. `save` sends only what changed and
 * resolves with the saved quiz, or null when only the completion rule changed.
 */
export function useQuizSettingsForm(
  quiz: QuizDetail,
  completionEnabled: boolean,
  initial: QuizSettingsInitial,
) {
  const { t, locale } = useI18n()
  const { update } = useQuizMutations(quiz.id, quiz.course_id)
  const { setRule, setPrerequisites } = useCompletionMutations(quiz.course_id)
  const [base, setBase] = useState(initial.base)
  const [settings, setSettings] = useState(initial.settings)
  const [completion, setCompletion] = useState(initial.completion)

  const quizChanged = hasChanges(base, initial.base) || hasChanges(settings, initial.settings)
  const completionChanged =
    completionEnabled && hasCompletionDraftChanges(completion, initial.completion)

  const save = async (): Promise<QuizDetail | null> => {
    if (completionEnabled) {
      const problem = validateCompletionDraft(completion)
      if (problem === 'auto_condition_required') {
        throw invalidField('mode', t('completion.form.errAutoConditionRequired'))
      }
      if (problem === 'min_grade_range') {
        throw invalidField('min_grade_percent', t('completion.form.errMinGradeRange'))
      }
    }

    let saved: QuizDetail | null = null
    if (quizChanged) {
      saved = await update.mutateAsync(
        toUpdateQuiz(base, settings, initial.base, initial.settings, locale),
      )
    }

    if (completionChanged) {
      try {
        await setRule.mutateAsync({
          activityId: quiz.id,
          request: toCompletionRuleRequest(completion),
        })
        await setPrerequisites.mutateAsync({
          activityId: quiz.id,
          prerequisiteActivityIds: completion.prerequisiteIds,
        })
      } catch (cause: unknown) {
        if (cause instanceof ApiError && cause.code === 'prerequisite_cycle') {
          throw invalidField('prerequisite_activity_ids', t('completion.form.errPrereqCycle'))
        }
        throw cause
      }
    }
    return saved
  }

  return {
    base,
    setBase,
    settings,
    setSettings,
    completion,
    setCompletion,
    isDirty: quizChanged || completionChanged,
    save,
  }
}

export type QuizSettingsFormState = ReturnType<typeof useQuizSettingsForm>
