import { useState } from 'react'
import { Checkbox, Input } from '../../../components/ui/index.ts'
import { useCourseMutations } from '../hooks/useCourseQueries.ts'
import { useCreatableCategories } from '../hooks/useCoursePermissions.ts'
import type { Course, UpdateCourseRequest } from '../types.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import { parseSeatLimit } from '../utils/parseSeatLimit.ts'
import { CourseFields } from './CourseFields.tsx'
import type { CourseFieldValues } from './CourseFields.tsx'
import { FormDialog } from './FormDialog.tsx'

export interface CourseSettingsDialogProps {
  readonly course: Course
  readonly categories: readonly CategoryNode[]
  readonly onClose: () => void
}

export function CourseSettingsDialog({ course, categories, onClose }: CourseSettingsDialogProps) {
  const { update } = useCourseMutations(course.id)
  const creatable = useCreatableCategories(categories)
  // Moving needs course:create at the destination; staying is always offered.
  const options = categories.filter(
    (node) => node.category.id === course.category_id || creatable.includes(node),
  )

  const [values, setValues] = useState<CourseFieldValues>({
    categoryId: course.category_id,
    code: course.code,
    title: course.title,
    shortName: course.short_name,
    summary: course.summary,
    visibility: course.visibility,
    maxStudents: course.max_students === undefined ? '' : String(course.max_students),
  })
  const [selfEnrol, setSelfEnrol] = useState(course.self_enrol_enabled)
  const [newKey, setNewKey] = useState('')
  const [removeKey, setRemoveKey] = useState(false)

  const submit = async () => {
    const maxStudents = parseSeatLimit(values.maxStudents)
    // Send only what changed, so concurrent edits to other fields survive.
    const body: UpdateCourseRequest = {
      ...(values.categoryId !== course.category_id ? { category_id: values.categoryId } : {}),
      ...(values.code !== course.code ? { code: values.code } : {}),
      ...(values.title !== course.title ? { title: values.title } : {}),
      ...(values.shortName !== course.short_name ? { short_name: values.shortName } : {}),
      ...(values.summary !== course.summary ? { summary: values.summary } : {}),
      ...(values.visibility !== course.visibility ? { visibility: values.visibility } : {}),
      ...(selfEnrol !== course.self_enrol_enabled ? { self_enrol_enabled: selfEnrol } : {}),
      ...(maxStudents !== (course.max_students ?? null) ? { max_students: maxStudents } : {}),
      ...(removeKey
        ? { enrollment_key: null }
        : newKey.trim() !== ''
          ? { enrollment_key: newKey }
          : {}),
    }
    if (Object.keys(body).length > 0) {
      await update.mutateAsync(body)
    }
  }

  return (
    <FormDialog
      title="Edit Settings"
      size="lg"
      submitLabel="Simpan perubahan"
      errorByStatus={{
        403: 'Anda tidak berwenang melakukan perubahan ini.',
        409: 'Kode kelas sudah dipakai, atau kelas baru saja dipindahkan. Muat ulang lalu coba lagi.',
      }}
      onSubmit={submit}
      onClose={onClose}
    >
      {(errors) => (
        <>
          <CourseFields
            values={values}
            categories={options}
            errors={errors}
            onChange={(changes) => setValues((current) => ({ ...current, ...changes }))}
          />
          <div className="space-y-3 border-t border-border pt-4">
            <Checkbox
              label="Izinkan pendaftaran mandiri"
              hint="Berlaku selama kelas berstatus published."
              checked={selfEnrol}
              onChange={(event) => setSelfEnrol(event.target.checked)}
            />
            <Input
              label={course.has_enrollment_key ? 'Ganti kunci pendaftaran' : 'Kunci pendaftaran'}
              name="enrollment_key"
              value={newKey}
              onChange={(event) => setNewKey(event.target.value)}
              hint={
                course.has_enrollment_key
                  ? 'Kunci saat ini tidak ditampilkan. Kosongkan agar tidak berubah.'
                  : 'Opsional. Tanpa kunci, siapa pun yang login dapat mendaftar.'
              }
              error={errors['enrollment_key']}
              disabled={removeKey}
              maxLength={128}
              autoComplete="off"
              spellCheck={false}
            />
            {course.has_enrollment_key && (
              <Checkbox
                label="Hapus kunci pendaftaran"
                checked={removeKey}
                onChange={(event) => setRemoveKey(event.target.checked)}
              />
            )}
          </div>
        </>
      )}
    </FormDialog>
  )
}
