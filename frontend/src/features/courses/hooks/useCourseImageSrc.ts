import { useEffect, useState } from 'react'
import { API_BASE_URL } from '../../../api/types.ts'
import { useAuthStore } from '../../../core/auth/index.ts'

/**
 * Resolves a course cover image URL for rendering in an <img>.
 *
 * Open courses (published, public, visible) are fetched directly by the browser
 * so anonymous catalog views and browser caching work with zero overhead.
 * Non-open courses (draft, archived, private, hidden) require a Bearer token,
 * which <img> cannot send; this hook fetches those with the active access token
 * into a temporary object URL and revokes it on cleanup.
 */
export function useCourseImageSrc(
  imageUrl: string | undefined,
  isOpen: boolean,
): string | undefined {
  const accessToken = useAuthStore((state) => state.accessToken)
  const [blobEntry, setBlobEntry] = useState<{
    readonly sourceKey: string
    readonly objectUrl: string
  } | null>(null)

  const needsAuthFetch =
    imageUrl !== undefined && imageUrl !== '' && !isOpen && accessToken !== null
  const sourceKey = needsAuthFetch ? `${imageUrl}:${accessToken}` : ''

  useEffect(() => {
    if (!needsAuthFetch || imageUrl === undefined || accessToken === null) {
      return
    }
    const controller = new AbortController()
    let createdUrl: string | null = null

    const load = async () => {
      try {
        const res = await fetch(`${API_BASE_URL}${imageUrl}`, {
          headers: { Authorization: `Bearer ${accessToken}` },
          credentials: 'include',
          signal: controller.signal,
        })
        if (!res.ok) {
          return
        }
        const blob = await res.blob()
        if (controller.signal.aborted) {
          return
        }
        createdUrl = URL.createObjectURL(blob)
        setBlobEntry({ sourceKey, objectUrl: createdUrl })
      } catch {
        // Fallback artwork renders automatically when the image cannot be loaded.
      }
    }

    void load()

    return () => {
      controller.abort()
      if (createdUrl !== null) {
        URL.revokeObjectURL(createdUrl)
      }
    }
  }, [accessToken, imageUrl, needsAuthFetch, sourceKey])

  if (imageUrl === undefined || imageUrl === '') {
    return undefined
  }
  if (isOpen) {
    return `${API_BASE_URL}${imageUrl}`
  }
  if (blobEntry !== null && blobEntry.sourceKey === sourceKey) {
    return blobEntry.objectUrl
  }
  return undefined
}
