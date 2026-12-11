import { useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { Button, Checkbox, Dialog, Input } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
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
  const { t, locale } = useI18n()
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
        title={t('course.dialog.createTitle')}
        size="sm"
        footer={<Button onClick={onClose}>{t('common.close')}</Button>}
      >
        {categoriesQuery.isPending ? (
          <p className="text-sm text-text-muted">{t('course.field.categoryLoading')}</p>
        ) : categoriesQuery.isError ? (
          <ErrorNotice
            message={toFormError(categoriesQuery.error, undefined, undefined, locale).message}
            onRetry={() => void categoriesQuery.refetch()}
          />
        ) : (
          <p className="text-sm text-text-muted">
            {t('course.dialog.noCategoriesPrefix')}{' '}
            {canManageCategories ? (
              <Link to="/admin/categories" className="font-medium text-primary underline">
                {t('course.dialog.createCategoryLink')}
              </Link>
            ) : (
              t('course.dialog.noCategoriesHint')
            )}
          </p>
        )}
      </Dialog>
    )
  }

  const submit = async () => {
    const maxStudents = parseSeatLimit(values.maxStudents, locale)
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
      title={t('course.dialog.createTitle')}
      description={t('course.dialog.createDesc')}
      size="lg"
      submitLabel={t('course.dialog.createSubmit')}
      pendingLabel={t('course.dialog.creating')}
      errorByStatus={{
        403: t('course.dialog.createForbidden'),
        409: t('course.dialog.codeConflict'),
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
              label={t('course.field.selfEnrol')}
              hint={t('course.field.selfEnrolHint')}
              checked={selfEnrol}
              onChange={(event) => setSelfEnrol(event.target.checked)}
            />
            {selfEnrol && (
              <Input
                label={t('course.field.enrolKey')}
                name="enrollment_key"
                value={enrollmentKey}
                onChange={(event) => setEnrollmentKey(event.target.value)}
                placeholder={t('course.field.enrolKeyPlaceholder')}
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
