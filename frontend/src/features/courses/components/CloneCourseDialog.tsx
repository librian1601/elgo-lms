import { useId, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { Button, Dialog, Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { useCloneCourseMutation } from '../hooks/useCourseQueries.ts'
import type { Course, CourseStatus, CourseVisibility } from '../types.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import {
  buildCloneCourseRequest,
  MAX_CODE_LENGTH,
  MAX_SHORT_NAME_LENGTH,
  MAX_TITLE_LENGTH,
  suggestCloneDraft,
  validateCloneDraft,
} from '../utils/courseTransfer.ts'
import type { CloneCourseDraft, CloneDraftErrorKey } from '../utils/courseTransfer.ts'
import { getCourseStatusMeta, getVisibilityLabel, toFormError } from '../utils/format.ts'
import { courseRoute } from '../utils/routes.ts'
import { CategoryCombobox } from './CategoryCombobox.tsx'
import { ErrorNotice } from './Feedback.tsx'

const CLONE_ERROR_KEYS: Readonly<Record<CloneDraftErrorKey, TranslationKey>> = {
  title_required: 'course.transfer.errTitleRequired',
  title_too_long: 'course.transfer.errTitleTooLong',
  short_name_required: 'course.transfer.errShortNameRequired',
  short_name_too_long: 'course.transfer.errShortNameTooLong',
  code_too_long: 'course.transfer.errCodeTooLong',
  category_required: 'course.transfer.errCategoryRequired',
}

export interface CloneCourseDialogProps {
  readonly course: Course
  readonly categories: readonly CategoryNode[]
  readonly onClose: () => void
}

export function CloneCourseDialog({ course, categories, onClose }: CloneCourseDialogProps) {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const formId = useId()
  const clone = useCloneCourseMutation(course.id)

  const defaultCategoryId = useMemo(() => {
    if (categories.some((node) => node.category.id === course.category_id)) {
      return course.category_id
    }
    return categories[0]?.category.id ?? ''
  }, [categories, course.category_id])

  const [draft, setDraft] = useState<CloneCourseDraft>(() =>
    suggestCloneDraft(course, t('course.transfer.cloneCopySuffix'), defaultCategoryId),
  )
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})

  const statusOptions = useMemo(
    () => [
      { value: 'draft', label: getCourseStatusMeta('draft', locale).label },
      { value: 'published', label: getCourseStatusMeta('published', locale).label },
    ],
    [locale],
  )

  const visibilityOptions = useMemo(
    () => [
      { value: 'private', label: getVisibilityLabel('private', locale) },
      { value: 'public', label: getVisibilityLabel('public', locale) },
    ],
    [locale],
  )

  const patch = (next: Partial<CloneCourseDraft>) => {
    setDraft((prev) => ({ ...prev, ...next }))
  }

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setFormError(null)
    setFieldErrors({})

    const clientErrors = validateCloneDraft(draft)
    if (Object.keys(clientErrors).length > 0) {
      const mapped: Record<string, string> = {}
      for (const [field, code] of Object.entries(clientErrors)) {
        if (code !== undefined) {
          mapped[field] = t(CLONE_ERROR_KEYS[code])
        }
      }
      setFieldErrors(mapped)
      setFormError(t('form.checkMarkedFields'))
      return
    }

    try {
      const created = await clone.mutateAsync(buildCloneCourseRequest(draft))
      onClose()
      await navigate(courseRoute(created.id))
    } catch (cause: unknown) {
      const parsed = toFormError(
        cause,
        {
          403: t('course.transfer.cloneForbidden'),
          409: t('course.transfer.cloneCodeTaken'),
        },
        {
          course_code_taken: t('course.transfer.cloneCodeTaken'),
        },
        locale,
      )
      setFormError(parsed.message)
      setFieldErrors(parsed.fields)
    }
  }

  return (
    <Dialog
      open
      size="md"
      title={t('course.transfer.cloneDialogTitle')}
      description={t('course.transfer.cloneDialogDesc')}
      preventClose={clone.isPending}
      closeOnBackdrop={false}
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={clone.isPending}>
            {t('common.cancel')}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            loading={clone.isPending}
            disabled={clone.isPending || categories.length === 0}
          >
            {clone.isPending ? t('course.transfer.cloning') : t('course.transfer.cloneSubmit')}
          </Button>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={(event) => void handleSubmit(event)} className="space-y-4">
        {formError !== null && <ErrorNotice message={formError} />}

        <Input
          label={t('course.transfer.cloneTitleLabel')}
          name="title"
          required
          maxLength={MAX_TITLE_LENGTH}
          value={draft.title}
          error={fieldErrors.title}
          disabled={clone.isPending}
          onChange={(event) => patch({ title: event.target.value })}
        />

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Input
            label={t('course.transfer.cloneShortNameLabel')}
            name="short_name"
            required
            maxLength={MAX_SHORT_NAME_LENGTH}
            value={draft.shortName}
            error={fieldErrors.short_name}
            disabled={clone.isPending}
            onChange={(event) => patch({ shortName: event.target.value })}
          />
          <Input
            label={t('course.transfer.cloneCodeLabel')}
            name="code"
            maxLength={MAX_CODE_LENGTH}
            hint={t('course.transfer.cloneCodeHint')}
            value={draft.code}
            error={fieldErrors.code}
            disabled={clone.isPending}
            onChange={(event) => patch({ code: event.target.value })}
          />
        </div>

        <CategoryCombobox
          label={t('course.transfer.cloneCategoryLabel')}
          value={draft.categoryId}
          categories={categories}
          error={fieldErrors.category_id}
          required
          onChange={(categoryId) => patch({ categoryId })}
        />

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Select
            label={t('course.transfer.cloneStatusLabel')}
            name="status"
            value={draft.status}
            options={statusOptions}
            disabled={clone.isPending}
            onChange={(event) => patch({ status: event.target.value as CourseStatus })}
          />
          <Select
            label={t('course.transfer.cloneVisibilityLabel')}
            name="visibility"
            value={draft.visibility}
            options={visibilityOptions}
            disabled={clone.isPending}
            onChange={(event) => patch({ visibility: event.target.value as CourseVisibility })}
          />
        </div>
      </form>
    </Dialog>
  )
}
