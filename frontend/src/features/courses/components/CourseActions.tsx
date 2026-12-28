import { useQueryClient } from '@tanstack/react-query'
import { Copy, Download } from 'lucide-react'
import { lazy, Suspense, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { exportCourseBackup } from '../api.ts'
import { useCreatableCategories } from '../hooks/useCoursePermissions.ts'
import { courseKeys, useCourseMutations } from '../hooks/useCourseQueries.ts'
import type { Course } from '../types.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import { triggerBlobDownload } from '../utils/courseTransfer.ts'
import { slugify, toFormError } from '../utils/format.ts'
import { courseSettingsRoute } from '../utils/routes.ts'
import { ConfirmDialog } from './ConfirmDialog.tsx'
import { ErrorNotice } from './Feedback.tsx'

const CloneCourseDialog = lazy(async () => {
  const module = await import('./CloneCourseDialog.tsx')
  return { default: module.CloneCourseDialog }
})

const EMPTY_CATEGORIES: readonly CategoryNode[] = Object.freeze([])

export interface CourseActionsProps {
  readonly course: Course
  readonly canEdit: boolean
  readonly canDelete: boolean
  readonly categories?: readonly CategoryNode[]
}

export function CourseActions({
  course,
  canEdit,
  canDelete,
  categories = EMPTY_CATEGORIES,
}: CourseActionsProps) {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const client = useQueryClient()
  const returnTo = useReturnToState()
  const { publish, archive, remove } = useCourseMutations(course.id)
  const creatableCategories = useCreatableCategories(categories)
  const canClone = canEdit && creatableCategories.length > 0
  const [dialog, setDialog] = useState<'archive' | 'delete' | 'clone' | null>(null)
  const [exporting, setExporting] = useState(false)
  const [exportError, setExportError] = useState<string | null>(null)
  const [exportNotice, setExportNotice] = useState<string | null>(null)
  const close = () => setDialog(null)

  if (!canEdit && !canDelete) {
    return null
  }

  const deleteAndLeave = async () => {
    await remove.mutateAsync()
    await navigate('/courses', { replace: true })
    client.removeQueries({ queryKey: courseKeys.detail(course.id) })
    client.removeQueries({ queryKey: courseKeys.enrollments(course.id) })
    void client.invalidateQueries({ queryKey: courseKeys.courses })
  }

  const handleExport = async () => {
    setExporting(true)
    setExportError(null)
    setExportNotice(null)
    try {
      const file = await exportCourseBackup(course.id)
      const fallbackSlug = slugify(course.short_name || course.code || 'course') || 'course'
      const filename = file.filename ?? `${fallbackSlug}-backup.elgo`
      triggerBlobDownload(file.blob, filename)
      setExportNotice(t('course.transfer.exportSuccess', { filename }))
    } catch (cause: unknown) {
      setExportError(
        toFormError(cause, { 403: t('course.transfer.exportForbidden') }, undefined, locale)
          .message,
      )
    } finally {
      setExporting(false)
    }
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        {canEdit && course.status !== 'published' && (
          <Button variant="primary" loading={publish.isPending} onClick={() => publish.mutate()}>
            {publish.isPending ? t('course.action.publishing') : t('course.action.publish')}
          </Button>
        )}
        {canEdit && course.status !== 'archived' && (
          <Button onClick={() => setDialog('archive')}>{t('course.action.archive')}</Button>
        )}
        {canEdit && (
          <Link
            to={courseSettingsRoute(course.id)}
            state={returnTo}
            className={buttonClassName('secondary')}
          >
            {t('course.action.settings')}
          </Link>
        )}
        {canClone && (
          <Button variant="secondary" onClick={() => setDialog('clone')}>
            <Copy className="h-4 w-4" aria-hidden="true" />
            <span>{t('course.transfer.cloneAction')}</span>
          </Button>
        )}
        {canEdit && (
          <Button
            variant="secondary"
            loading={exporting}
            disabled={exporting}
            onClick={() => void handleExport()}
          >
            <Download className="h-4 w-4" aria-hidden="true" />
            <span>
              {exporting ? t('course.transfer.exporting') : t('course.transfer.exportAction')}
            </span>
          </Button>
        )}
        {canDelete && (
          <Button variant="ghost-danger" onClick={() => setDialog('delete')}>
            {t('course.action.deleteCourse')}
          </Button>
        )}
      </div>

      {exportNotice !== null && (
        <p role="status" className="text-sm font-medium text-success-foreground">
          {exportNotice}
        </p>
      )}
      {exportError !== null && <ErrorNotice message={exportError} />}

      {publish.isError && (
        <ErrorNotice
          message={
            toFormError(
              publish.error,
              {
                403: t('course.action.publishError403'),
                409: t('course.action.publishError409'),
              },
              undefined,
              locale,
            ).message
          }
        />
      )}

      {dialog === 'clone' && canClone && (
        <Suspense fallback={null}>
          <CloneCourseDialog
            course={course}
            categories={creatableCategories}
            onClose={close}
          />
        </Suspense>
      )}

      {dialog === 'archive' && (
        <ConfirmDialog
          title={t('course.action.archive')}
          confirmLabel={t('course.action.archive')}
          pendingLabel={t('course.action.archiving')}
          tone="primary"
          errorByStatus={{
            403: t('course.action.archiveError403'),
            409: t('course.action.archiveError409'),
          }}
          onConfirm={async () => {
            await archive.mutateAsync()
          }}
          onClose={close}
        >
          <p>
            {t('course.action.archiveBodyPrefix')}{' '}
            <span className="font-semibold">{course.title}</span>?{' '}
            {t('course.action.archiveBodySuffix')}
          </p>
        </ConfirmDialog>
      )}

      {dialog === 'delete' && (
        <ConfirmDialog
          title={t('course.action.deleteTitle')}
          confirmLabel={t('course.action.deleteConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('course.action.deleteForbidden') }}
          onConfirm={deleteAndLeave}
          onClose={close}
        >
          <p>
            {t('course.action.deleteBodyPrefix')}{' '}
            <span className="font-semibold">{course.title}</span> (
            <span translate="no" className="font-mono">
              {course.code}
            </span>
            )? {t('course.action.deleteBodySuffix')}
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}
