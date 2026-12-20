import { Select } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'
import type { CourseGroupFilterState } from '../hooks.ts'

export interface CourseGroupFilterProps {
  readonly filter: CourseGroupFilterState
  readonly className?: string
  /** Names the control for assistive technology only, beside other bare filters. */
  readonly compact?: boolean
}

/**
 * Narrows a course screen to one group. Shown only when the course has
 * groups the user may see; otherwise it renders nothing.
 */
export function CourseGroupFilter({ filter, className, compact = false }: CourseGroupFilterProps) {
  const { t } = useI18n()
  if (filter.groups.length === 0) {
    return null
  }
  return (
    <div className={className ?? 'w-full sm:w-64'}>
      <Select
        {...(compact ? { 'aria-label': t('groups.filter.label') } : { label: t('groups.filter.label') })}
        name="group"
        value={filter.groupId ?? ''}
        onChange={(event) => filter.setGroupId(event.target.value)}
        options={[
          { value: '', label: t('groups.filter.all') },
          ...filter.groups.map((group) => ({ value: group.id, label: group.name })),
        ]}
      />
    </div>
  )
}
