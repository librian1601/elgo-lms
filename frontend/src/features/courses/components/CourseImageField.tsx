import { Trash2 } from 'lucide-react'
import { useCallback, useState } from 'react'
import { Button, FileDropzone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { useCourseImageSrc } from '../hooks/useCourseImageSrc.ts'
import { validateCourseImageFile } from '../utils/courseDraft.ts'
import type { CourseImageFileError } from '../utils/courseDraft.ts'
import { CourseCover } from './CourseCover.tsx'

const COURSE_IMAGE_ACCEPT = '.png,.jpg,.jpeg,.webp,image/png,image/jpeg,image/webp'

const IMAGE_ERROR_KEY: Readonly<Record<CourseImageFileError, TranslationKey>> = {
  svg_rejected: 'course.form.imageSvgRejected',
  type_rejected: 'course.form.imageTypeRejected',
  too_large: 'course.form.imageTooLarge',
}

export interface CourseImageFieldProps {
  readonly seed: string
  readonly code: string
  readonly courseName: string
  readonly currentImageUrl: string | undefined
  readonly isOpenCourse: boolean
  readonly imageFile: File | null
  readonly deleteImage: boolean
  readonly onChange: (patch: {
    readonly imageFile?: File | null
    readonly deleteImage?: boolean
  }) => void
  readonly error?: string
}

/**
 * Course cover image uploader (safe raster PNG, JPEG, WebP only) with live
 * preview, explicit SVG rejection, and clear/remove controls.
 */
export function CourseImageField({
  seed,
  code,
  courseName,
  currentImageUrl,
  isOpenCourse,
  imageFile,
  deleteImage,
  onChange,
  error,
}: CourseImageFieldProps) {
  const { t } = useI18n()
  const [problem, setProblem] = useState<CourseImageFileError | null>(null)
  const resolvedCurrentSrc = useCourseImageSrc(
    imageFile === null && !deleteImage ? currentImageUrl : undefined,
    isOpenCourse,
  )

  const previewRef = useCallback(
    (node: HTMLImageElement | null) => {
      if (node === null || imageFile === null) {
        return
      }
      const objectUrl = URL.createObjectURL(imageFile)
      node.src = objectUrl
      return () => {
        node.removeAttribute('src')
        URL.revokeObjectURL(objectUrl)
      }
    },
    [imageFile],
  )

  const handlePick = (picked: File) => {
    const issue = validateCourseImageFile(picked)
    setProblem(issue)
    if (issue === null) {
      onChange({ imageFile: picked, deleteImage: false })
    }
  }

  const hasCurrentImage = currentImageUrl !== undefined && currentImageUrl !== '' && !deleteImage
  const effectiveError = problem !== null ? t(IMAGE_ERROR_KEY[problem]) : error

  return (
    <div className="space-y-3">
      <div className="grid gap-4 md:grid-cols-[16rem_minmax(0,1fr)] md:items-start">
        {/* Live 16:9 proportional preview */}
        <div className="space-y-2">
          <p className="text-sm font-medium text-foreground">
            {imageFile !== null ? t('course.form.imageNewPreview') : t('course.form.imageCurrent')}
          </p>
          <div className="relative aspect-[16/9] w-full overflow-hidden rounded-md border border-border bg-surface-muted">
            {imageFile !== null ? (
              <img
                ref={previewRef}
                alt={t('course.form.imageAlt', { title: courseName || code || 'course' })}
                className="h-full w-full object-cover"
              />
            ) : resolvedCurrentSrc !== undefined ? (
              <img
                src={resolvedCurrentSrc}
                alt={t('course.form.imageAlt', { title: courseName || code || 'course' })}
                className="h-full w-full object-cover"
              />
            ) : (
              <CourseCover seed={seed} code={code} className="h-full border-b-0" />
            )}
          </div>
          {imageFile === null && !hasCurrentImage && (
            <p className="text-xs text-text-muted">
              {deleteImage ? t('course.form.imageMarkedDelete') : t('course.form.imageFallbackNote')}
            </p>
          )}
        </div>

        {/* Drag-and-drop zone + action controls */}
        <div className="min-w-0 space-y-3">
          <FileDropzone
            label={t('course.form.imageLabel')}
            prompt={t('course.form.imageDrop')}
            chooseLabel={t('course.form.imageChoose')}
            accept={COURSE_IMAGE_ACCEPT}
            hint={t('course.form.imageHint')}
            error={effectiveError}
            onFile={handlePick}
          />

          {imageFile !== null && (
            <div className="flex flex-wrap items-center gap-3 text-sm text-text-muted">
              <span className="min-w-0 truncate">
                {t('course.form.imageSelected', { name: imageFile.name })}
              </span>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  setProblem(null)
                  onChange({ imageFile: null })
                }}
              >
                {t('course.form.imageClear')}
              </Button>
            </div>
          )}

          {currentImageUrl !== undefined && currentImageUrl !== '' && imageFile === null && (
            <div className="flex flex-wrap items-center gap-3">
              {deleteImage ? (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => onChange({ deleteImage: false })}
                >
                  {t('course.form.imageUndoDelete')}
                </Button>
              ) : (
                <Button
                  variant="ghost-danger"
                  size="sm"
                  onClick={() => onChange({ deleteImage: true })}
                >
                  <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{t('course.form.imageRemove')}</span>
                </Button>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
