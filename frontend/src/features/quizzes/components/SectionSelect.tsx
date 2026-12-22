import { Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { QuizSection } from '../types.ts'

export interface SectionSelectProps {
  /** The sub-tests of the quiz, in order. */
  readonly sections: readonly QuizSection[]
  /** Null for the questions outside any sub-test. */
  readonly value: string | null
  readonly onChange: (sectionId: string | null) => void
}

/** Chooses the sub-test that new questions go into. */
export function SectionSelect({ sections, value, onChange }: SectionSelectProps) {
  const { t } = useI18n()
  return (
    <Select
      label={t('quiz.sections.target')}
      name="section_id"
      value={value ?? ''}
      options={[
        ...sections.map((section) => ({ value: section.id, label: section.title })),
        { value: '', label: t('quiz.sections.outside') },
      ]}
      onChange={(event) => onChange(event.target.value === '' ? null : event.target.value)}
    />
  )
}
