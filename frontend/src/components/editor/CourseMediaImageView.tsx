import { NodeViewWrapper } from '@tiptap/react'
import type { ReactNodeViewProps } from '@tiptap/react'
import { X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { apiDownload } from '../../api/client.ts'
import { API_BASE_URL } from '../../api/types.ts'
import { useAuthStore } from '../../core/auth/index.ts'
import { useI18n } from '../../core/i18n/index.ts'
import { cn } from '../ui/cn.ts'
import { isSafeCourseMediaSrc } from './imageUpload.ts'

/**
 * Resolves a safe course media path into a displayable src for the live editor.
 * Authenticated viewers fetch with Bearer auth so draft/private course images
 * render immediately while the persisted HTML keeps the permanent relative URL.
 */
function useEditorCourseMediaSrc(src: string | null): string | undefined {
  const accessToken = useAuthStore((state) => state.accessToken)
  const [blobEntry, setBlobEntry] = useState<{
    readonly sourceKey: string
    readonly objectUrl: string
  } | null>(null)

  const valid = isSafeCourseMediaSrc(src)
  const needsAuthFetch = valid && accessToken !== null
  const sourceKey = needsAuthFetch ? `${src}:${accessToken}` : ''

  useEffect(() => {
    if (!needsAuthFetch || !valid) {
      return
    }
    const controller = new AbortController()
    let objectUrl: string | null = null

    const load = async () => {
      try {
        const downloaded = await apiDownload(src, {
          accept: 'image/png,image/jpeg,image/webp,*/*',
          signal: controller.signal,
        })
        if (controller.signal.aborted) {
          return
        }
        objectUrl = URL.createObjectURL(downloaded.blob)
        setBlobEntry({ sourceKey, objectUrl })
      } catch {
        // Leave placeholder frame if the media could not be loaded.
      }
    }

    void load()

    return () => {
      controller.abort()
      if (objectUrl !== null) {
        URL.revokeObjectURL(objectUrl)
      }
    }
  }, [needsAuthFetch, sourceKey, src, valid])

  if (!valid) {
    return undefined
  }
  if (!needsAuthFetch) {
    return `${API_BASE_URL}${src}`
  }
  if (blobEntry !== null && blobEntry.sourceKey === sourceKey) {
    return blobEntry.objectUrl
  }
  return undefined
}

export function CourseMediaImageView({
  node,
  selected,
  deleteNode,
  editor,
}: ReactNodeViewProps) {
  const { t } = useI18n()
  const rawSrc: unknown = node.attrs['src']
  const rawAlt: unknown = node.attrs['alt']
  const src = typeof rawSrc === 'string' ? rawSrc : null
  const alt = typeof rawAlt === 'string' ? rawAlt : ''
  const resolvedSrc = useEditorCourseMediaSrc(src)

  return (
    <NodeViewWrapper as="figure" className="my-3 inline-block max-w-full align-top">
      <div
        className={cn(
          'group relative inline-block max-w-full overflow-hidden rounded-sm border border-border bg-surface-muted',
          selected && 'ring-2 ring-primary ring-offset-2 ring-offset-surface',
        )}
      >
        {resolvedSrc !== undefined ? (
          <img
            src={resolvedSrc}
            alt={alt || t('editor.imageAltMissing')}
            className="block max-h-96 max-w-full object-contain"
          />
        ) : (
          <div
            role="status"
            aria-label={t('editor.imageUploading')}
            className="flex h-36 w-56 items-center justify-center px-4 text-xs text-text-muted"
          >
            {alt || t('editor.imageAltMissing')}
          </div>
        )}
        {editor.isEditable && (
          <button
            type="button"
            contentEditable={false}
            aria-label={t('editor.imageRemoveAria')}
            onClick={deleteNode}
            className="absolute end-1.5 top-1.5 inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-sm border border-border bg-surface/95 text-foreground shadow-sm transition-colors hover:bg-danger-soft hover:text-danger-foreground focus-visible:outline-2 focus-visible:outline-primary"
          >
            <X className="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        )}
      </div>
      {alt !== '' && (
        <figcaption className="mt-1 text-xs text-text-muted">{alt}</figcaption>
      )}
    </NodeViewWrapper>
  )
}
