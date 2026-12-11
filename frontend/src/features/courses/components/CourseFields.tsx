import { Input, Select, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { CourseVisibility } from '../types.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import { getVisibilityLabel } from '../utils/format.ts'

export interface CourseFieldValues {
  readonly categoryId: string
  readonly code: string
  readonly title: string
  readonly shortName: string
  readonly summary: string
  readonly visibility: CourseVisibility
  readonly maxStudents: string
}

export interface CourseFieldsProps {
  readonly values: CourseFieldValues
  readonly categories: readonly CategoryNode[]
  readonly errors: Readonly<Record<string, string>>
  readonly onChange: (changes: Partial<CourseFieldValues>) => void
}

const VISIBILITIES: readonly CourseVisibility[] = ['public', 'private']

/** The fields that creating and editing a course share. */
export function CourseFields({ values, categories, errors, onChange }: CourseFieldsProps) {
  const { t, locale } = useI18n()

  return (
    <>
      <Select
        label={t('course.field.category')}
        name="category_id"
        value={values.categoryId}
        onChange={(event) => onChange({ categoryId: event.target.value })}
        placeholder={t('course.field.categorySelect')}
        options={categories.map((node) => ({ value: node.category.id, label: node.path }))}
        error={errors['category_id']}
        required
      />
      <div className="grid gap-4 sm:grid-cols-[10rem_minmax(0,1fr)]">
        <Input
          label={t('course.field.code')}
          name="code"
          value={values.code}
          onChange={(event) => onChange({ code: event.target.value })}
          placeholder={t('course.field.codePlaceholder')}
          error={errors['code']}
          maxLength={50}
          autoComplete="off"
          spellCheck={false}
          mono
          required
        />
        <Input
          label={t('course.field.title')}
          name="title"
          value={values.title}
          onChange={(event) => onChange({ title: event.target.value })}
          placeholder={t('course.field.titlePlaceholder')}
          error={errors['title']}
          maxLength={200}
          autoComplete="off"
          required
        />
      </div>
      <Input
        label={t('course.field.shortName')}
        name="short_name"
        value={values.shortName}
        onChange={(event) => onChange({ shortName: event.target.value })}
        placeholder={t('course.field.shortNamePlaceholder')}
        error={errors['short_name']}
        maxLength={100}
        autoComplete="off"
      />
      <Textarea
        label={t('course.field.summary')}
        name="summary"
        value={values.summary}
        onChange={(event) => onChange({ summary: event.target.value })}
        error={errors['summary']}
        maxLength={10000}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <Select
          label={t('course.field.visibility')}
          name="visibility"
          value={values.visibility}
          onChange={(event) =>
            onChange({ visibility: event.target.value === 'private' ? 'private' : 'public' })
          }
          options={VISIBILITIES.map((value) => ({
            value,
            label: getVisibilityLabel(value, locale),
          }))}
          error={errors['visibility']}
        />
        <Input
          label={t('course.field.maxStudents')}
          name="max_students"
          inputMode="numeric"
          value={values.maxStudents}
          onChange={(event) => onChange({ maxStudents: event.target.value })}
          hint={t('course.field.maxStudentsHint')}
          error={errors['max_students']}
          autoComplete="off"
        />
      </div>
    </>
  )
}
