import { FileArchive, Upload } from 'lucide-react'
import { useId, useMemo, useRef, useState } from 'react'
import type { ChangeEvent, FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { Button, Dialog, Input, Select, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { useRestoreCourseBackupMutation } from '../hooks/useCourseQueries.ts'
import type { CourseStatus, CourseVisibility } from '../types.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import {
  BACKUP_ERROR_CODE_KEYS,
  formatBackupFileSize,
  MAX_CODE_LENGTH,
  MAX_SHORT_NAME_LENGTH,
  MAX_TITLE_LENGTH,
  validateBackupFile,
  validateRestoreDraft,
} from '../utils/courseTransfer.ts'
import type { RestoreDraftErrorKey } from '../utils/courseTransfer.ts'
import { getCourseStatusMeta, getVisibilityLabel, toFormError } from '../utils/format.ts'
import { courseRoute } from '../utils/routes.ts'
import { CategoryCombobox } from './CategoryCombobox.tsx'
import { ErrorNotice } from './Feedback.tsx'

const RESTORE_ERROR_KEYS: Readonly<Record<RestoreDraftErrorKey, TranslationKey>> = {
  file_required: 'course.transfer.errFileRequired',
  file_extension: 'course.transfer.errFileExtension',
  file_empty: 'course.transfer.errFileEmpty',
  file_too_large: 'course.transfer.errFileTooLarge',
  category_required: 'course.transfer.errCategoryRequired',
  title_too_long: 'course.transfer.errTitleTooLong',
  short_name_too_long: 'course.transfer.errShortNameTooLong',
  code_too_long: 'course.transfer.errCodeTooLong',
}

export interface RestoreCourseDialogProps {
  readonly categories: readonly CategoryNode[]
  readonly defaultCategoryId?: string
  readonly onClose: () => void
}

export function RestoreCourseDialog({
  categories,
  defaultCategoryId,
  onClose,
}: RestoreCourseDialogProps) {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const formId = useId()
  const fileInputId = useId()
  const fileErrorId = useId()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const restore = useRestoreCourseBackupMutation()

  const initialCategoryId = useMemo(() => {
    if (
      defaultCategoryId !== undefined &&
      defaultCategoryId !== '' &&
      categories.some((node) => node.category.id === defaultCategoryId)
    ) {
      return defaultCategoryId
    }
    return categories[0]?.category.id ?? ''
  }, [categories, defaultCategoryId])

  const [file, setFile] = useState<File | null>(null)
  const [categoryId, setCategoryId] = useState(initialCategoryId)
  const [title, setTitle] = useState('')
  const [shortName, setShortName] = useState('')
  const [code, setCode] = useState('')
  const [status, setStatus] = useState<CourseStatus>('draft')
  const [visibility, setVisibility] = useState<CourseVisibility>('private')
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

  const errorByCode = useMemo(() => {
    const mapped: Record<string, string> = {}
    for (const [errCode, key] of Object.entries(BACKUP_ERROR_CODE_KEYS)) {
      mapped[errCode] = t(key)
    }
    return mapped
  }, [t])

  const handleFileChange = (event: ChangeEvent<HTMLInputElement>) => {
    const picked = event.target.files?.[0] ?? null
    setFile(picked)
    setFormError(null)
    if (picked !== null) {
      const check = validateBackupFile(picked)
      setFieldErrors((prev) => {
        const next = { ...prev }
        if (check !== null) {
          next.file = t(RESTORE_ERROR_KEYS[check])
        } else {
          delete next.file
        }
        return next
      })
    }
  }

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setFormError(null)
    setFieldErrors({})

    const clientErrors = validateRestoreDraft({
      file,
      categoryId,
      title,
      shortName,
      code,
      status,
      visibility,
    })
    if (Object.keys(clientErrors).length > 0) {
      const mapped: Record<string, string> = {}
      for (const [field, errKey] of Object.entries(clientErrors)) {
        if (errKey !== undefined) {
          mapped[field] = t(RESTORE_ERROR_KEYS[errKey])
        }
      }
      setFieldErrors(mapped)
      setFormError(t('form.checkMarkedFields'))
      return
    }
    if (file === null) {
      return
    }

    try {
      const created = await restore.mutateAsync({
        file,
        categoryId,
        title: title.trim() !== '' ? title.trim() : undefined,
        shortName: shortName.trim() !== '' ? shortName.trim() : undefined,
        code: code.trim() !== '' ? code.trim() : undefined,
        status,
        visibility,
      })
      onClose()
      await navigate(courseRoute(created.id))
    } catch (cause: unknown) {
      const parsed = toFormError(
        cause,
        {
          403: t('course.transfer.restoreForbidden'),
          409: t('course.transfer.cloneCodeTaken'),
          413: t('course.transfer.errBackupTooLarge'),
        },
        errorByCode,
        locale,
      )
      setFormError(parsed.message)
      setFieldErrors(parsed.fields)
    }
  }

  const hasFileError = fieldErrors.file !== undefined && fieldErrors.file !== ''

  return (
    <Dialog
      open
      size="md"
      title={t('course.transfer.restoreDialogTitle')}
      description={t('course.transfer.restoreDialogDesc')}
      preventClose={restore.isPending}
      closeOnBackdrop={false}
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={restore.isPending}>
            {t('common.cancel')}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            loading={restore.isPending}
            disabled={restore.isPending || categories.length === 0}
          >
            {restore.isPending ? t('course.transfer.restoring') : t('course.transfer.restoreSubmit')}
          </Button>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={(event) => void handleSubmit(event)} className="space-y-4">
        {formError !== null && <ErrorNotice message={formError} />}

        {categories.length === 0 && (
          <ErrorNotice message={t('course.transfer.restoreNoCategories')} />
        )}

        <div className="space-y-1.5">
          <label htmlFor={fileInputId} className="block text-sm font-medium text-foreground">
            {t('course.transfer.restoreFileLabel')}
            <span className="ms-0.5 text-danger" aria-hidden="true">
              *
            </span>
          </label>
          <div
            className={cn(
              'flex flex-col items-start justify-between gap-3 rounded-md border border-dashed bg-surface-muted/50 p-4 sm:flex-row sm:items-center',
              hasFileError ? 'border-danger' : 'border-border',
            )}
          >
            <div className="flex min-w-0 items-center gap-3">
              <span
                aria-hidden="true"
                className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-sm bg-accent-soft text-accent-foreground"
              >
                <FileArchive className="h-4 w-4" />
              </span>
              <div className="min-w-0 space-y-0.5">
                {file !== null ? (
                  <p className="truncate text-sm font-medium text-foreground">
                    {t('course.transfer.restoreSelectedFile', {
                      name: file.name,
                      size: formatBackupFileSize(file.size),
                    })}
                  </p>
                ) : (
                  <p className="text-sm text-text-muted">{t('course.transfer.restoreFileHint')}</p>
                )}
              </div>
            </div>
            <input
              ref={fileInputRef}
              id={fileInputId}
              name="file"
              type="file"
              accept=".elgo,application/zip"
              disabled={restore.isPending}
              aria-invalid={hasFileError ? true : undefined}
              aria-describedby={hasFileError ? fileErrorId : undefined}
              onChange={handleFileChange}
              className="sr-only"
            />
            <Button
              variant="secondary"
              size="sm"
              disabled={restore.isPending}
              onClick={() => fileInputRef.current?.click()}
              className="shrink-0"
            >
              <Upload className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('course.transfer.restoreFileChoose')}</span>
            </Button>
          </div>
          {file !== null && (
            <p className="text-xs text-text-muted">{t('course.transfer.restoreFileHint')}</p>
          )}
          {hasFileError && (
            <p id={fileErrorId} role="alert" className="text-xs text-danger">
              {fieldErrors.file}
            </p>
          )}
        </div>

        <CategoryCombobox
          label={t('course.transfer.restoreCategoryLabel')}
          value={categoryId}
          categories={categories}
          error={fieldErrors.category_id}
          required
          onChange={setCategoryId}
        />

        <Input
          label={t('course.transfer.restoreTitleLabel')}
          name="title"
          maxLength={MAX_TITLE_LENGTH}
          placeholder={t('course.transfer.restoreTitlePlaceholder')}
          value={title}
          error={fieldErrors.title}
          disabled={restore.isPending}
          onChange={(event) => setTitle(event.target.value)}
        />

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Input
            label={t('course.transfer.restoreShortNameLabel')}
            name="short_name"
            maxLength={MAX_SHORT_NAME_LENGTH}
            placeholder={t('course.transfer.restoreShortNamePlaceholder')}
            value={shortName}
            error={fieldErrors.short_name}
            disabled={restore.isPending}
            onChange={(event) => setShortName(event.target.value)}
          />
          <Input
            label={t('course.transfer.restoreCodeLabel')}
            name="code"
            maxLength={MAX_CODE_LENGTH}
            placeholder={t('course.transfer.restoreCodePlaceholder')}
            value={code}
            error={fieldErrors.code}
            disabled={restore.isPending}
            onChange={(event) => setCode(event.target.value)}
          />
        </div>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Select
            label={t('course.transfer.restoreStatusLabel')}
            name="status"
            value={status}
            options={statusOptions}
            disabled={restore.isPending}
            onChange={(event) => setStatus(event.target.value as CourseStatus)}
          />
          <Select
            label={t('course.transfer.restoreVisibilityLabel')}
            name="visibility"
            value={visibility}
            options={visibilityOptions}
            disabled={restore.isPending}
            onChange={(event) => setVisibility(event.target.value as CourseVisibility)}
          />
        </div>
      </form>
    </Dialog>
  )
}
