import { Copy, Download } from 'lucide-react'
import { lazy, Suspense, useState } from 'react'
import { Button } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { exportCourseBackup } from '../api.ts'
import type { Course } from '../types.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import { triggerBlobDownload } from '../utils/courseTransfer.ts'
import { slugify, toFormError } from '../utils/format.ts'
import { ErrorNotice } from './Feedback.tsx'

const CloneCourseDialog = lazy(async () => {
  const module = await import('./CloneCourseDialog.tsx')
  return { default: module.CloneCourseDialog }
})

export interface CourseTransferSectionProps {
  readonly course: Course
  /** Categories where the current user holds course:create; empty hides Clone. */
  readonly creatableCategories: readonly CategoryNode[]
}

/**
 * Sibling card rendered below the Course Settings form (no card-in-card nesting)
 * exposing Course Clone and Portable .elgo Backup export.
 */
export function CourseTransferSection({
  course,
  creatableCategories,
}: CourseTransferSectionProps) {
  const { t, locale } = useI18n()
  const [cloneOpen, setCloneOpen] = useState(false)
  const [exporting, setExporting] = useState(false)
  const [exportError, setExportError] = useState<string | null>(null)
  const [exportNotice, setExportNotice] = useState<string | null>(null)

  const canClone = creatableCategories.length > 0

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
    <section
      aria-labelledby="course-transfer-heading"
      className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card"
    >
      <div className="space-y-1">
        <h2
          id="course-transfer-heading"
          className="font-display text-lg font-medium tracking-tight text-foreground"
        >
          {t('course.transfer.sectionTitle')}
        </h2>
        <p className="max-w-prose text-sm text-text-muted">{t('course.transfer.sectionDesc')}</p>
      </div>

      {exportError !== null && <ErrorNotice message={exportError} />}
      {exportNotice !== null && (
        <p role="status" className="text-sm font-medium text-success-foreground">
          {exportNotice}
        </p>
      )}

      <div className="flex flex-wrap items-center gap-2.5">
        {canClone && (
          <Button variant="secondary" onClick={() => setCloneOpen(true)}>
            <Copy className="h-4 w-4" aria-hidden="true" />
            <span>{t('course.transfer.cloneAction')}</span>
          </Button>
        )}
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
      </div>

      {cloneOpen && canClone && (
        <Suspense fallback={null}>
          <CloneCourseDialog
            course={course}
            categories={creatableCategories}
            onClose={() => setCloneOpen(false)}
          />
        </Suspense>
      )}
    </section>
  )
}
