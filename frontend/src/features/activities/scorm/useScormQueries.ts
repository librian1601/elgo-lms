import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback } from 'react'
import { useAuthStore } from '../../../core/auth/index.ts'
import { completionKeys } from '../../completion/hooks/useCompletionQueries.ts'
import { gradebookKeys } from '../../gradebook/hooks/useGradebookQueries.ts'
import { getScorm, launchScorm, listScormAttempts } from './api.ts'

export const scormKeys = {
  /** Everything read from one package. */
  activity: (activityId: string) => ['scorm', activityId] as const,
  detail: (activityId: string, viewer: string | null) =>
    ['scorm', activityId, 'detail', viewer] as const,
  attempts: (activityId: string, viewer: string | null) =>
    ['scorm', activityId, 'attempts', viewer] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useScormQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: scormKeys.detail(activityId, viewer),
    queryFn: ({ signal }) => getScorm(activityId, signal),
    enabled: enabled && activityId !== '' && viewer !== null,
    refetchOnMount: 'always',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useScormAttemptsQuery(
  activityId: string,
  page: { readonly limit: number; readonly offset: number },
) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...scormKeys.attempts(activityId, viewer), page.limit, page.offset],
    queryFn: ({ signal }) => listScormAttempts(activityId, page, signal),
    enabled: viewer !== null,
    placeholderData: keepPreviousData,
    refetchOnMount: 'always',
    retry: false,
  })
}

/** Opens an item of the package. The launch is for one player and is not cached. */
export function useScormLaunchMutation(activityId: string) {
  return useMutation({
    mutationFn: (scoId: string | undefined) => launchScorm(activityId, scoId),
    gcTime: 0,
  })
}

/** Reads again what the end of a SCO can change. */
export function useScormRefresh(courseId: string, activityId: string) {
  const client = useQueryClient()
  return useCallback(async () => {
    void client.invalidateQueries({ queryKey: completionKeys.all })
    void client.invalidateQueries({ queryKey: gradebookKeys.course(courseId) })
    await client.invalidateQueries({ queryKey: scormKeys.activity(activityId) })
  }, [client, courseId, activityId])
}
