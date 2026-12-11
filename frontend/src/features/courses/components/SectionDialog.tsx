import { useState } from 'react'
import { Checkbox, Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useSectionMutations } from '../hooks/useCourseQueries.ts'
import type { Section } from '../types.ts'
import { FormDialog } from './FormDialog.tsx'

export interface SectionDialogProps {
  readonly courseId: string
  /** Null appends a new section. */
  readonly section: Section | null
  readonly onClose: () => void
}

export function SectionDialog({ courseId, section, onClose }: SectionDialogProps) {
  const { t } = useI18n()
  const { create, update } = useSectionMutations(courseId)
  const [title, setTitle] = useState(section?.title ?? '')
  const [summary, setSummary] = useState(section?.summary ?? '')
  const [isVisible, setIsVisible] = useState(section?.is_visible ?? true)

  const submit = async () => {
    const body = { title, summary, is_visible: isVisible }
    if (section === null) {
      await create.mutateAsync(body)
    } else {
      await update.mutateAsync({ sectionId: section.id, body })
    }
  }

  return (
    <FormDialog
      title={
        section === null
          ? t('course.sectionDialog.createTitle')
          : t('course.sectionDialog.editTitle')
      }
      submitLabel={
        section === null ? t('course.sectionDialog.createSubmit') : t('common.saveChanges')
      }
      errorByStatus={{ 403: t('course.sectionDialog.forbidden') }}
      onSubmit={submit}
      onClose={onClose}
    >
      {(errors) => (
        <>
          <Input
            label={t('course.sectionDialog.titleLabel')}
            name="title"
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            placeholder={t('course.sectionDialog.titlePlaceholder')}
            error={errors['title']}
            maxLength={200}
            autoComplete="off"
            required
          />
          <Textarea
            label={t('course.sectionDialog.summaryLabel')}
            name="summary"
            rows={5}
            value={summary}
            onChange={(event) => setSummary(event.target.value)}
            error={errors['summary']}
            maxLength={10000}
          />
          <Checkbox
            label={t('course.sectionDialog.visibleLabel')}
            checked={isVisible}
            onChange={(event) => setIsVisible(event.target.checked)}
          />
        </>
      )}
    </FormDialog>
  )
}
