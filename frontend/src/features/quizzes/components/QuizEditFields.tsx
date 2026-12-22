import { useCallback } from 'react'
import { Checkbox, Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { uploadCourseMedia } from '../../activities/api.ts'
import { useCourseActivitiesQuery } from '../../activities/hooks/useActivityQueries.ts'
import { CompletionRuleFields } from '../../completion/components/CompletionRuleFields.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import type { QuizSettingsFormState } from '../hooks/useQuizSettingsForm.ts'
import type { QuizDetail } from '../types.ts'
import { QuizSettingsFields } from './QuizSettingsFields.tsx'

export interface QuizEditFieldsProps {
  readonly quiz: QuizDetail
  readonly form: QuizSettingsFormState
  readonly completionEnabled: boolean
  readonly errors: Readonly<Record<string, string>>
}

/** Every setting of an existing quiz: its identity, exam rules and completion. */
export function QuizEditFields({ quiz, form, completionEnabled, errors }: QuizEditFieldsProps) {
  const { t } = useI18n()
  const courseQuery = useCourseQuery(quiz.course_id)
  const courseActivities = useCourseActivitiesQuery(quiz.course_id).data?.items ?? []
  const { base, setBase, settings, setSettings, completion, setCompletion } = form

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(quiz.course_id, file)
      return { url: uploaded.url }
    },
    [quiz.course_id],
  )

  return (
    <>
      <FormSection title={t('quiz.settings.sectionGeneral')}>
        <Input
          label={t('activity.field.title')}
          name="title"
          value={base.title}
          onChange={(event) => setBase((current) => ({ ...current, title: event.target.value }))}
          error={errors['title']}
          maxLength={200}
          autoComplete="off"
          required
        />
        <Textarea
          label={t('activity.field.summary')}
          name="summary"
          rows={3}
          value={base.summary}
          onChange={(event) =>
            setBase((current) => ({ ...current, summary: event.target.value }))
          }
          error={errors['summary']}
          maxLength={10000}
        />
        <Checkbox
          label={t('activity.field.visible')}
          checked={base.is_visible}
          onChange={(event) =>
            setBase((current) => ({ ...current, is_visible: event.target.checked }))
          }
        />
      </FormSection>
      <FormSection title={t('quiz.settings.sectionRules')} divided>
        <QuizSettingsFields
          value={settings}
          onChange={(changes) => setSettings((current) => ({ ...current, ...changes }))}
          errors={errors}
          maxScoreFromSections={quiz.sections.length > 0}
          onImageUpload={handleImageUpload}
          imageMaxBytes={courseQuery.data?.max_upload_bytes}
        />
      </FormSection>
      {completionEnabled && (
        <CompletionRuleFields
          activityKind="quiz"
          currentActivityId={quiz.id}
          courseActivities={courseActivities}
          value={completion}
          onChange={(changes) => setCompletion((current) => ({ ...current, ...changes }))}
          errors={errors}
        />
      )}
    </>
  )
}
