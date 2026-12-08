import { useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { Button, Checkbox, Dialog, Input } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useCategoriesQuery, useCreateCourseMutation } from '../hooks/useCourseQueries.ts'
import { useCreatableCategories } from '../hooks/useCoursePermissions.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import { toFormError } from '../utils/format.ts'
import { parseSeatLimit } from '../utils/parseSeatLimit.ts'
import { CourseFields } from './CourseFields.tsx'
import type { CourseFieldValues } from './CourseFields.tsx'
import { ErrorNotice } from './Feedback.tsx'
import { FormDialog } from './FormDialog.tsx'

const EMPTY_VALUES: CourseFieldValues = {
  categoryId: '',
  code: '',
  title: '',
  shortName: '',
  summary: '',
  visibility: 'public',
  maxStudents: '',
}

export interface CreateCourseDialogProps {
  readonly onClose: () => void
}

export function CreateCourseDialog({ onClose }: CreateCourseDialogProps) {
  const navigate = useNavigate()
  const canManageCategories = useHasCapability('category:manage')
  const categoriesQuery = useCategoriesQuery(canManageCategories)
  const createCourse = useCreateCourseMutation()

  const [values, setValues] = useState(EMPTY_VALUES)
  const [selfEnrol, setSelfEnrol] = useState(false)
  const [enrollmentKey, setEnrollmentKey] = useState('')

  const nodes = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )
  const categories = useCreatableCategories(nodes)

  if (categoriesQuery.data === undefined || categories.length === 0) {
    return (
      <Dialog
        open
        onClose={onClose}
        title="Buat Kelas Baru"
        size="sm"
        footer={<Button onClick={onClose}>Tutup</Button>}
      >
        {categoriesQuery.isPending ? (
          <p className="text-sm text-text-muted">Memuat kategori…</p>
        ) : categoriesQuery.isError ? (
          <ErrorNotice
            message={toFormError(categoriesQuery.error).message}
            onRetry={() => void categoriesQuery.refetch()}
          />
        ) : (
          <p className="text-sm text-text-muted">
            Belum ada kategori yang bisa Anda pakai untuk membuat kelas.{' '}
            {canManageCategories ? (
              <Link to="/admin/categories" className="font-medium text-primary underline">
                Buat kategori terlebih dahulu
              </Link>
            ) : (
              'Minta administrator menyiapkan kategori.'
            )}
          </p>
        )}
      </Dialog>
    )
  }

  const submit = async () => {
    const maxStudents = parseSeatLimit(values.maxStudents)
    const course = await createCourse.mutateAsync({
      category_id: values.categoryId,
      code: values.code,
      title: values.title,
      short_name: values.shortName,
      summary: values.summary,
      visibility: values.visibility,
      self_enrol_enabled: selfEnrol,
      ...(selfEnrol && enrollmentKey.trim() !== '' ? { enrollment_key: enrollmentKey } : {}),
      ...(maxStudents !== null ? { max_students: maxStudents } : {}),
    })
    void navigate(`/courses/${course.id}`)
  }

  return (
    <FormDialog
      title="Buat Kelas Baru"
      description="Kelas dibuat sebagai draft. Anda terdaftar sebagai pengajarnya."
      size="lg"
      submitLabel="Buat kelas"
      pendingLabel="Membuat…"
      errorByStatus={{
        403: 'Anda tidak berwenang membuat kelas di kategori ini.',
        409: 'Kode kelas sudah dipakai. Gunakan kode lain.',
      }}
      onSubmit={submit}
      onClose={onClose}
    >
      {(errors) => (
        <>
          <CourseFields
            values={values}
            categories={categories}
            errors={errors}
            onChange={(changes) => setValues((current) => ({ ...current, ...changes }))}
          />
          <div className="space-y-3 border-t border-border pt-4">
            <Checkbox
              label="Izinkan pendaftaran mandiri"
              hint="Berlaku setelah kelas di-publish."
              checked={selfEnrol}
              onChange={(event) => setSelfEnrol(event.target.checked)}
            />
            {selfEnrol && (
              <Input
                label="Kunci pendaftaran (opsional)"
                name="enrollment_key"
                value={enrollmentKey}
                onChange={(event) => setEnrollmentKey(event.target.value)}
                error={errors['enrollment_key']}
                maxLength={128}
                autoComplete="off"
                spellCheck={false}
              />
            )}
          </div>
        </>
      )}
    </FormDialog>
  )
}
