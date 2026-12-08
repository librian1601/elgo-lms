import { Input, Select, Textarea } from '../../../components/ui/index.ts'
import type { CourseVisibility } from '../types.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import { VISIBILITY_LABELS } from '../utils/format.ts'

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

/** The fields that creating and editing a course share. */
export function CourseFields({ values, categories, errors, onChange }: CourseFieldsProps) {
  return (
    <>
      <Select
        label="Kategori"
        name="category_id"
        value={values.categoryId}
        onChange={(event) => onChange({ categoryId: event.target.value })}
        placeholder="Pilih kategori…"
        options={categories.map((node) => ({ value: node.category.id, label: node.path }))}
        error={errors['category_id']}
        required
      />
      <div className="grid gap-4 sm:grid-cols-[10rem_minmax(0,1fr)]">
        <Input
          label="Kode kelas"
          name="code"
          value={values.code}
          onChange={(event) => onChange({ code: event.target.value })}
          placeholder="IF-101…"
          error={errors['code']}
          maxLength={50}
          autoComplete="off"
          spellCheck={false}
          mono
          required
        />
        <Input
          label="Judul"
          name="title"
          value={values.title}
          onChange={(event) => onChange({ title: event.target.value })}
          error={errors['title']}
          maxLength={200}
          autoComplete="off"
          required
        />
      </div>
      <Input
        label="Nama singkat (opsional)"
        name="short_name"
        value={values.shortName}
        onChange={(event) => onChange({ shortName: event.target.value })}
        error={errors['short_name']}
        maxLength={100}
        autoComplete="off"
      />
      <Textarea
        label="Ringkasan (opsional)"
        name="summary"
        value={values.summary}
        onChange={(event) => onChange({ summary: event.target.value })}
        error={errors['summary']}
        maxLength={10000}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <Select
          label="Visibilitas"
          name="visibility"
          value={values.visibility}
          onChange={(event) =>
            onChange({ visibility: event.target.value === 'private' ? 'private' : 'public' })
          }
          options={Object.entries(VISIBILITY_LABELS).map(([value, label]) => ({ value, label }))}
          error={errors['visibility']}
        />
        <Input
          label="Kuota peserta didik"
          name="max_students"
          inputMode="numeric"
          value={values.maxStudents}
          onChange={(event) => onChange({ maxStudents: event.target.value })}
          hint="Kosongkan jika tanpa batas."
          error={errors['max_students']}
          autoComplete="off"
        />
      </div>
    </>
  )
}
