import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import * as api from './api.ts'
import type { GlossaryEntryInput, GlossarySearch } from './types.ts'

export const glossaryKeys = {
  /** Everything read from one glossary. */
  activity: (activityId: string) => ['glossaries', activityId] as const,
  detail: (activityId: string) => ['glossaries', activityId, 'detail'] as const,
  entries: (activityId: string) => ['glossaries', activityId, 'entries'] as const,
  entry: (activityId: string, entryId: string) =>
    ['glossaries', activityId, 'entry', entryId] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useGlossaryQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...glossaryKeys.detail(activityId), viewer],
    queryFn: ({ signal }) => api.getGlossary(activityId, signal),
    enabled: enabled && viewer !== null && activityId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useGlossaryEntriesQuery(activityId: string, search: GlossarySearch) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...glossaryKeys.entries(activityId), viewer, search],
    queryFn: ({ signal }) => api.listGlossaryEntries(activityId, search, signal),
    enabled: viewer !== null,
    placeholderData: keepPreviousData,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useGlossaryEntryQuery(activityId: string, entryId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...glossaryKeys.entry(activityId, entryId), viewer],
    queryFn: ({ signal }) => api.getGlossaryEntry(activityId, entryId, signal),
    enabled: viewer !== null && entryId !== '',
    retry: false,
  })
}

export function useGlossaryEntryMutations(activityId: string) {
  const client = useQueryClient()
  // A removed entry's own query is left alone: it would answer 404.
  const refreshLists = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: glossaryKeys.detail(activityId) }),
      client.invalidateQueries({ queryKey: glossaryKeys.entries(activityId) }),
    ])

  return {
    create: useMutation({
      mutationFn: (body: GlossaryEntryInput) => api.createGlossaryEntry(activityId, body),
      onSuccess: refreshLists,
    }),
    update: useMutation({
      mutationFn: ({
        entryId,
        body,
      }: {
        readonly entryId: string
        readonly body: GlossaryEntryInput
      }) => api.updateGlossaryEntry(activityId, entryId, body),
      onSuccess: refreshLists,
    }),
    remove: useMutation({
      mutationFn: (entryId: string) => api.deleteGlossaryEntry(activityId, entryId),
      onSuccess: refreshLists,
    }),
    // Another teacher may have decided first, so a failure refreshes as well.
    approve: useMutation({
      mutationFn: (entryId: string) => api.approveGlossaryEntry(activityId, entryId),
      onSettled: refreshLists,
    }),
    reject: useMutation({
      mutationFn: (entryId: string) => api.rejectGlossaryEntry(activityId, entryId),
      onSettled: refreshLists,
    }),
  }
}
