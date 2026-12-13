import {
  ChevronDown,
  ChevronUp,
  Download,
  File,
  FileArchive,
  FileAudio,
  FileCode,
  FileImage,
  FileSpreadsheet,
  FileText,
  FileVideo,
  FolderArchive,
  Trash2,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Button, buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { downloadFolderZip, resolveDownloadUrl } from '../api.ts'
import { useFolderFileMutations, useFolderFilesQuery } from '../hooks/useActivityQueries.ts'
import type { FolderFile } from '../types.ts'
import {
  classifyFileKind,
  effectiveFolderPerFileLimit,
  MAX_FOLDER_FILES,
  MAX_FOLDER_TOTAL_BYTES,
  MAX_FOLDER_UPLOAD_BATCH,
  validateFolderUploadBatch,
} from '../utils/folderFiles.ts'
import type { FileVisualKind } from '../utils/folderFiles.ts'
import { formatBytes } from '../utils/format.ts'
import { MultiFileDropzone } from './MultiFileDropzone.tsx'

const FILE_ICONS: Readonly<Record<FileVisualKind, LucideIcon>> = {
  pdf: FileText,
  image: FileImage,
  spreadsheet: FileSpreadsheet,
  archive: FileArchive,
  code: FileCode,
  audio: FileAudio,
  video: FileVideo,
  document: FileText,
  other: File,
}

export interface FolderViewProps {
  readonly activityId: string
  readonly activityTitle: string
  readonly initialFiles?: readonly FolderFile[]
  readonly courseMaxUploadBytes?: number
  readonly canManage: boolean
  readonly effectiveEditMode: boolean
  readonly heading?: string
  readonly description?: string
}

function triggerBlobDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}

function fallbackZipFilename(title: string): string {
  const cleaned = title
    .trim()
    .replace(/[^a-zA-Z0-9._-]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 80)
  return `${cleaned || 'folder'}.zip`
}

/**
 * Multi-file Folder viewer and (when Edit Mode is ON) drag-and-drop uploader,
 * reorderer, and remover. Loaded lazily in its own chunk via ActivityRegistryView.
 */
export function FolderView({
  activityId,
  activityTitle,
  initialFiles,
  courseMaxUploadBytes,
  canManage,
  effectiveEditMode,
  heading,
  description,
}: FolderViewProps) {
  const { t, locale, formatNumber } = useI18n()
  const filesQuery = useFolderFilesQuery(activityId, initialFiles)
  const { upload, remove, reorder } = useFolderFileMutations(activityId)
  const [deleting, setDeleting] = useState<FolderFile | null>(null)
  const [uploadError, setUploadError] = useState<string | undefined>(undefined)
  const [zipPending, setZipPending] = useState(false)
  const [zipError, setZipError] = useState<string | null>(null)

  const files = useMemo(
    () => (filesQuery.data?.items ?? []).toSorted((a, b) => a.position - b.position),
    [filesQuery.data?.items],
  )
  const totalBytes = useMemo(
    () => files.reduce((sum, item) => sum + item.size_bytes, 0),
    [files],
  )
  const perFileLimit = effectiveFolderPerFileLimit(courseMaxUploadBytes)
  const canEditFiles = canManage && effectiveEditMode

  const handleUpload = async (picked: readonly File[]) => {
    setUploadError(undefined)
    const problem = validateFolderUploadBatch(picked, {
      existingCount: files.length,
      existingBytes: totalBytes,
      perFileLimitBytes: perFileLimit,
    })
    if (problem !== null) {
      switch (problem.kind) {
        case 'batch_limit':
          setUploadError(t('activity.folder.errBatchLimit', { max: problem.max }))
          return
        case 'max_files':
          setUploadError(t('activity.folder.errMaxFiles', { max: problem.max }))
          return
        case 'empty_file':
          setUploadError(t('activity.folder.errEmptyFile', { name: problem.name }))
          return
        case 'too_large':
          setUploadError(
            t('activity.folder.errTooLarge', {
              name: problem.name,
              limit: formatBytes(problem.limit, locale),
            }),
          )
          return
        case 'max_total':
          setUploadError(
            t('activity.folder.errMaxTotal', {
              limit: formatBytes(problem.limit, locale),
            }),
          )
          return
      }
    }
    try {
      await upload.mutateAsync(picked)
    } catch (cause: unknown) {
      setUploadError(toFormError(cause, {}, {}, locale).message || t('activity.folder.uploadFailed'))
    }
  }

  const move = (index: number, offset: -1 | 1) => {
    const next = [...files]
    const current = next[index]
    const target = next[index + offset]
    if (current === undefined || target === undefined) {
      return
    }
    next[index] = target
    next[index + offset] = current
    reorder.mutate(next)
  }

  const handleDownloadAll = async () => {
    if (zipPending || files.length === 0) {
      return
    }
    setZipPending(true)
    setZipError(null)
    try {
      const downloaded = await downloadFolderZip(activityId)
      triggerBlobDownload(downloaded.blob, downloaded.filename ?? fallbackZipFilename(activityTitle))
    } catch (cause: unknown) {
      setZipError(toFormError(cause, {}, {}, locale).message || t('activity.folder.zipError'))
    } finally {
      setZipPending(false)
    }
  }

  const countLabel =
    files.length === 1
      ? t('activity.folder.fileCountOne')
      : t('activity.folder.fileCount', { count: formatNumber(files.length) })

  return (
    <section className="overflow-hidden rounded-md border border-border bg-surface shadow-card">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-4 sm:px-6">
        <div className="min-w-0 space-y-0.5">
          {heading !== undefined && (
            <h2 className="font-display text-lg font-medium text-foreground">{heading}</h2>
          )}
          {description !== undefined && (
            <p className="text-xs text-text-muted">{description}</p>
          )}
          <p className="flex flex-wrap items-center gap-x-3 text-sm text-text-muted">
            <span className="font-medium text-foreground">{countLabel}</span>
            {files.length > 0 && (
              <span className="font-mono text-xs tabular-nums">
                {formatBytes(totalBytes, locale)}
              </span>
            )}
          </p>
        </div>

        {files.length > 0 && (
          <Button
            variant="primary"
            size="sm"
            loading={zipPending}
            onClick={() => void handleDownloadAll()}
          >
            <FolderArchive className="h-4 w-4" aria-hidden="true" />
            <span>
              {zipPending
                ? t('activity.folder.downloadingZip')
                : t('activity.folder.downloadAllZip')}
            </span>
          </Button>
        )}
      </div>

      {zipError !== null && (
        <div className="border-b border-border px-5 py-3 sm:px-6">
          <ErrorNotice message={zipError} />
        </div>
      )}

      {reorder.isError && (
        <div className="border-b border-border px-5 py-3 sm:px-6">
          <ErrorNotice message={t('activity.folder.reorderError')} />
        </div>
      )}

      {filesQuery.isPending && files.length === 0 ? (
        <p aria-live="polite" className="px-5 py-6 text-sm text-text-muted sm:px-6">
          {t('activity.folder.loading')}
        </p>
      ) : filesQuery.isError && files.length === 0 ? (
        <div className="px-5 py-5 sm:px-6">
          <ErrorNotice
            message={toFormError(filesQuery.error, {}, {}, locale).message}
            onRetry={() => void filesQuery.refetch()}
          />
        </div>
      ) : files.length === 0 ? (
        <p className="px-5 py-7 text-sm text-text-muted sm:px-6">
          {canEditFiles
            ? t('activity.folder.emptyTeacher')
            : canManage
              ? t('activity.folder.emptyTeacherHint')
              : t('activity.folder.emptyStudent')}
        </p>
      ) : (
        <ul className="divide-y divide-border px-5 sm:px-6">
          {files.map((file, index) => {
            const visualKind = classifyFileKind(file.original_filename, file.content_type)
            const Icon = FILE_ICONS[visualKind]
            return (
              <li
                key={file.id}
                className="flex flex-wrap items-center gap-x-3 gap-y-2 py-3.5"
              >
                <span
                  aria-hidden="true"
                  className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-sm bg-activity-folder-bg text-activity-folder-fg"
                >
                  <Icon className="h-4 w-4" />
                </span>
                <div className="min-w-0 flex-1 basis-48">
                  <p
                    translate="no"
                    className="text-sm font-medium wrap-anywhere text-foreground"
                  >
                    {file.original_filename}
                  </p>
                  <p className="flex flex-wrap items-center gap-x-3 text-xs text-text-muted">
                    <span className="font-mono tabular-nums">
                      {formatBytes(file.size_bytes, locale)}
                    </span>
                    {file.content_type !== '' &&
                      file.content_type !== 'application/octet-stream' && (
                        <span className="wrap-anywhere">{file.content_type}</span>
                      )}
                  </p>
                </div>

                <div className="ms-auto flex flex-wrap items-center gap-1">
                  <a
                    href={resolveDownloadUrl(file.download_url)}
                    download={file.original_filename}
                    aria-label={t('activity.file.downloadAria', { name: file.original_filename })}
                    className={buttonClassName('secondary', 'sm')}
                  >
                    <Download className="h-3.5 w-3.5" aria-hidden="true" />
                    <span>{t('grading.download')}</span>
                  </a>

                  {canEditFiles && (
                    <>
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={index === 0 || reorder.isPending}
                        aria-label={t('activity.folder.moveUp', { name: file.original_filename })}
                        onClick={() => move(index, -1)}
                      >
                        <ChevronUp className="h-4 w-4" aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={index === files.length - 1 || reorder.isPending}
                        aria-label={t('activity.folder.moveDown', { name: file.original_filename })}
                        onClick={() => move(index, 1)}
                      >
                        <ChevronDown className="h-4 w-4" aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        aria-label={t('activity.folder.deleteAria', {
                          name: file.original_filename,
                        })}
                        onClick={() => setDeleting(file)}
                      >
                        <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                      </Button>
                    </>
                  )}
                </div>
              </li>
            )
          })}
        </ul>
      )}

      {canEditFiles && (
        <div className="border-t border-border bg-bg/35 px-5 py-5 sm:px-6">
          <MultiFileDropzone
            prompt={
              upload.isPending ? t('activity.folder.uploading') : t('activity.folder.dropPrompt')
            }
            chooseLabel={t('activity.folder.chooseFiles')}
            hint={t('activity.folder.limitHint', {
              perFile: formatBytes(perFileLimit, locale),
              maxBatch: MAX_FOLDER_UPLOAD_BATCH,
              maxFiles: MAX_FOLDER_FILES,
              maxTotal: formatBytes(MAX_FOLDER_TOTAL_BYTES, locale),
            })}
            error={uploadError}
            disabled={upload.isPending}
            onFiles={(picked) => void handleUpload(picked)}
          />
        </div>
      )}

      {deleting !== null && (
        <ConfirmDialog
          title={t('activity.folder.deleteTitle')}
          confirmLabel={t('activity.folder.deleteConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('activity.folder.deleteForbidden') }}
          onConfirm={() => remove.mutateAsync(deleting.id)}
          onClose={() => setDeleting(null)}
        >
          <p>{t('activity.folder.deleteBody', { name: deleting.original_filename })}</p>
        </ConfirmDialog>
      )}
    </section>
  )
}
