import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { BackgroundJob } from '../../completion/types.ts'
import {
  emptyTrash,
  getTrashSettings,
  listTrash,
  purgeTrashItem,
  restoreTrashItem,
  startStorageCleanup,
  updateTrashSettings,
} from './api.ts'
import type { TrashQuery } from './trashLogic.ts'
import type {
  EmptyTrashRequest,
  EmptyTrashResult,
  TrashEntityType,
  TrashList,
  TrashPurgeResult,
  TrashSettings,
} from './types.ts'

export const trashKeys = {
  all: ['admin', 'trash'] as const,
  list: (query: TrashQuery) => ['admin', 'trash', 'list', query] as const,
  settings: ['admin', 'trash', 'settings'] as const,
}

export interface TrashTarget {
  readonly entityType: TrashEntityType
  readonly id: string
}

export function useTrashListQuery(query: TrashQuery) {
  return useQuery<TrashList, Error>({
    queryKey: trashKeys.list(query),
    queryFn: ({ signal }) => listTrash(query, signal),
    // Paging and typing in the search keep the last page on screen.
    placeholderData: keepPreviousData,
  })
}

export function useTrashSettingsQuery() {
  return useQuery<TrashSettings, Error>({
    queryKey: trashKeys.settings,
    queryFn: ({ signal }) => getTrashSettings(signal),
  })
}

/** Restoring, purging or emptying changes every list and count. */
function useInvalidateTrash(): () => Promise<void> {
  const client = useQueryClient()
  return () => client.invalidateQueries({ queryKey: trashKeys.all })
}

export function useRestoreTrashItemMutation() {
  const invalidate = useInvalidateTrash()
  return useMutation<void, Error, TrashTarget>({
    mutationFn: ({ entityType, id }) => restoreTrashItem(entityType, id),
    onSettled: invalidate,
  })
}

export function usePurgeTrashItemMutation() {
  const invalidate = useInvalidateTrash()
  return useMutation<TrashPurgeResult, Error, TrashTarget>({
    mutationFn: ({ entityType, id }) => purgeTrashItem(entityType, id),
    onSettled: invalidate,
  })
}

export function useEmptyTrashMutation() {
  const invalidate = useInvalidateTrash()
  return useMutation<EmptyTrashResult, Error, EmptyTrashRequest>({
    mutationFn: emptyTrash,
    onSettled: invalidate,
  })
}

export function useUpdateTrashSettingsMutation() {
  const client = useQueryClient()
  return useMutation<TrashSettings, Error, number>({
    mutationFn: updateTrashSettings,
    onSuccess: (saved) => {
      client.setQueryData(trashKeys.settings, saved)
    },
  })
}

export function useStartStorageCleanupMutation() {
  return useMutation<BackgroundJob, Error, void>({
    mutationFn: () => startStorageCleanup(),
  })
}
