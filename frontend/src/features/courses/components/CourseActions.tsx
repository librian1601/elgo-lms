import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { Button } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { courseKeys, useCourseMutations } from '../hooks/useCourseQueries.ts'
import type { Course } from '../types.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import { toFormError } from '../utils/format.ts'
import { ConfirmDialog } from './ConfirmDialog.tsx'
import { CourseSettingsDialog } from './CourseSettingsDialog.tsx'
import { ErrorNotice } from './Feedback.tsx'

export interface CourseActionsProps {
  readonly course: Course
  readonly categories: readonly CategoryNode[]
  readonly canEdit: boolean
  readonly canDelete: boolean
}

export function CourseActions({ course, categories, canEdit, canDelete }: CourseActionsProps) {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const client = useQueryClient()
  const { publish, archive, remove } = useCourseMutations(course.id)
  const [dialog, setDialog] = useState<'settings' | 'archive' | 'delete' | null>(null)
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
          <Button onClick={() => setDialog('settings')}>{t('course.action.settings')}</Button>
        )}
        {canDelete && (
          <Button variant="ghost-danger" onClick={() => setDialog('delete')}>
            {t('course.action.deleteCourse')}
          </Button>
        )}
      </div>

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

      {dialog === 'settings' && (
        <CourseSettingsDialog course={course} categories={categories} onClose={close} />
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
