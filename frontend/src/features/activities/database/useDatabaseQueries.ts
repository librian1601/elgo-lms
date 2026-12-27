import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import { completionKeys } from '../../completion/hooks/useCompletionQueries.ts'
import {
  approveDatabaseEntry,
  createDatabaseEntry,
  createDatabaseField,
  deleteDatabaseEntry,
  deleteDatabaseField,
  getDatabase,
  getDatabaseEntry,
  listDatabaseEntries,
  reorderDatabaseFields,
  updateDatabaseEntry,
  updateDatabaseField,
} from './api.ts'
import type { DatabaseEntriesSearch, SaveDatabaseEntryInput } from './api.ts'
import type { DatabaseFieldInput } from './types.ts'

const DOWNLOAD_REFRESH_MS = 4 * 60_000

export const databaseKeys = {
  activity: (activityId: string) => ['database', activityId] as const,
  entries: (activityId: string) => ['database', activityId, 'entries'] as const,
  entriesQuery: (activityId: string, search: DatabaseEntriesSearch, viewer: string | null) =>
    ['database', activityId, 'entries', search, viewer] as const,
  entry: (activityId: string, entryId: string) =>
    ['database', activityId, 'entry', entryId] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useDatabaseQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...databaseKeys.activity(activityId), viewer],
    queryFn: ({ signal }) => getDatabase(activityId, signal),
    enabled: enabled && activityId !== '' && viewer !== null,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useDatabaseEntriesQuery(
  activityId: string,
  search: DatabaseEntriesSearch,
  enabled = true,
) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: databaseKeys.entriesQuery(activityId, search, viewer),
    queryFn: ({ signal }) => listDatabaseEntries(activityId, search, signal),
    enabled: enabled && activityId !== '' && viewer !== null,
    refetchInterval: (query) => {
      const hasFiles = query.state.data?.items.some((item) =>
        item.values.some((v) => v.file !== undefined),
      )
      return hasFiles ? DOWNLOAD_REFRESH_MS : false
    },
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useDatabaseEntryQuery(activityId: string, entryId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...databaseKeys.entry(activityId, entryId), viewer],
    queryFn: ({ signal }) => getDatabaseEntry(activityId, entryId, signal),
    enabled: enabled && activityId !== '' && entryId !== '' && viewer !== null,
    refetchInterval: (query) => {
      const hasFiles = query.state.data?.entry.values.some((v) => v.file !== undefined)
      return hasFiles ? DOWNLOAD_REFRESH_MS : false
    },
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useDatabaseMutations(activityId: string) {
  const client = useQueryClient()

  const invalidateAll = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: databaseKeys.activity(activityId) }),
      client.invalidateQueries({ queryKey: databaseKeys.entries(activityId) }),
    ])

  const invalidateWithCompletion = () =>
    Promise.all([
      invalidateAll(),
      client.invalidateQueries({ queryKey: completionKeys.all }),
    ])

  return {
    createField: useMutation({
      mutationFn: (input: DatabaseFieldInput) => createDatabaseField(activityId, input),
      onSuccess: () => invalidateAll(),
    }),
    updateField: useMutation({
      mutationFn: (args: { readonly fieldId: string; readonly input: DatabaseFieldInput }) =>
        updateDatabaseField(activityId, args.fieldId, args.input),
      onSuccess: () => invalidateAll(),
    }),
    deleteField: useMutation({
      mutationFn: (fieldId: string) => deleteDatabaseField(activityId, fieldId),
      onSuccess: () => invalidateAll(),
    }),
    reorderFields: useMutation({
      mutationFn: (fieldIds: readonly string[]) => reorderDatabaseFields(activityId, fieldIds),
      onSuccess: () => invalidateAll(),
    }),
    createEntry: useMutation({
      mutationFn: (input: SaveDatabaseEntryInput) => createDatabaseEntry(activityId, input),
      onSuccess: () => invalidateWithCompletion(),
    }),
    updateEntry: useMutation({
      mutationFn: (args: { readonly entryId: string; readonly input: SaveDatabaseEntryInput }) =>
        updateDatabaseEntry(activityId, args.entryId, args.input),
      onSuccess: (_, args) =>
        Promise.all([
          invalidateWithCompletion(),
          client.invalidateQueries({ queryKey: databaseKeys.entry(activityId, args.entryId) }),
        ]),
    }),
    deleteEntry: useMutation({
      mutationFn: (entryId: string) => deleteDatabaseEntry(activityId, entryId),
      onSuccess: () => invalidateWithCompletion(),
    }),
    approveEntry: useMutation({
      mutationFn: (entryId: string) => approveDatabaseEntry(activityId, entryId),
      onSuccess: (_, entryId) =>
        Promise.all([
          invalidateWithCompletion(),
          client.invalidateQueries({ queryKey: databaseKeys.entry(activityId, entryId) }),
        ]),
    }),
  }
}
