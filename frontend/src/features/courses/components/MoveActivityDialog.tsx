import { useId, useState } from 'react'
import { Button, Dialog, RadioGroup, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { Activity } from '../../activities/types.ts'
import type { Section } from '../types.ts'

export type TargetPlace = 'start' | 'end'

export interface MoveActivityDialogProps {
  readonly activity: Activity
  /** Every section of the course, in order; the current one is not offered. */
  readonly sections: readonly Section[]
  readonly onMove: (sectionId: string, place: TargetPlace) => void
  readonly onClose: () => void
}

/** Moves an activity to another section without dragging. */
export function MoveActivityDialog({
  activity,
  sections,
  onMove,
  onClose,
}: MoveActivityDialogProps) {
  const { t } = useI18n()
  const formId = useId()
  const options = sections.flatMap((section, index) =>
    section.id === activity.section_id
      ? []
      : [{ value: section.id, label: `${index + 1}. ${section.title}` }],
  )
  const [sectionId, setSectionId] = useState(options[0]?.value ?? '')
  const [place, setPlace] = useState<TargetPlace>('end')

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('course.syllabus.moveTitle')}
      description={activity.title}
      size="sm"
      footer={
        <>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" type="submit" form={formId} disabled={sectionId === ''}>
            {t('course.syllabus.moveSubmit')}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault()
          onMove(sectionId, place)
          onClose()
        }}
      >
        <Select
          label={t('course.syllabus.targetSection')}
          options={options}
          value={sectionId}
          onChange={(event) => setSectionId(event.target.value)}
        />
        <RadioGroup
          legend={t('course.syllabus.targetPlace')}
          name={`${formId}-place`}
          value={place}
          options={[
            { value: 'start', label: t('course.syllabus.placeStart') },
            { value: 'end', label: t('course.syllabus.placeEnd') },
          ]}
          onChange={setPlace}
        />
      </form>
    </Dialog>
  )
}
