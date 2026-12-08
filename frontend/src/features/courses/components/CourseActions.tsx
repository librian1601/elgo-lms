import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { Button } from '../../../components/ui/index.ts'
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
            {publish.isPending ? 'Publishing…' : 'Publish'}
          </Button>
        )}
        {canEdit && course.status !== 'archived' && (
          <Button onClick={() => setDialog('archive')}>Archive</Button>
        )}
        {canEdit && <Button onClick={() => setDialog('settings')}>Edit Settings</Button>}
        {canDelete && (
          <Button
            variant="ghost-danger"
            onClick={() => setDialog('delete')}
          >
            Delete Course
          </Button>
        )}
      </div>

      {publish.isError && (
        <ErrorNotice
          message={
            toFormError(publish.error, { 403: 'Anda tidak berwenang menerbitkan kelas ini.' })
              .message
          }
        />
      )}

      {dialog === 'settings' && (
        <CourseSettingsDialog course={course} categories={categories} onClose={close} />
      )}

      {dialog === 'archive' && (
        <ConfirmDialog
          title="Archive"
          confirmLabel="Archive"
          pendingLabel="Archiving…"
          tone="primary"
          errorByStatus={{ 403: 'Anda tidak berwenang mengarsipkan kelas ini.' }}
          onConfirm={async () => {
            await archive.mutateAsync()
          }}
          onClose={close}
        >
          <p>
            Arsipkan <span className="font-semibold">{course.title}</span>? Kelas tidak lagi tampil
            sebagai kelas aktif dan pendaftaran mandiri ditutup. Anda dapat menekan Publish lagi
            kapan saja.
          </p>
        </ConfirmDialog>
      )}

      {dialog === 'delete' && (
        <ConfirmDialog
          title="Delete Course"
          confirmLabel="Delete Course"
          pendingLabel="Deleting…"
          errorByStatus={{ 403: 'Anda tidak berwenang menghapus kelas ini.' }}
          onConfirm={deleteAndLeave}
          onClose={close}
        >
          <p>
            Hapus <span className="font-semibold">{course.title}</span> (
            <span translate="no" className="font-mono">
              {course.code}
            </span>
            )? Peserta tidak dapat lagi membuka kelas ini.
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}
