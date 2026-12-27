import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import * as api from './api.ts'
import { applyOptimisticNoteVote } from './guards.ts'
import type {
  CreateStickyNoteColumnRequest,
  CreateStickyNoteRequest,
  StickyNotesBoard,
  UpdateStickyNoteColumnRequest,
  UpdateStickyNoteRequest,
  UpdateStickyNotesRequest,
} from './types.ts'

export const stickyNotesKeys = {
  activity: (activityId: string) => ['sticky-notes', activityId] as const,
  board: (activityId: string) => ['sticky-notes', activityId, 'board'] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useStickyNotesQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...stickyNotesKeys.board(activityId), viewer],
    queryFn: ({ signal }) => api.getStickyNotes(activityId, signal),
    enabled: enabled && viewer !== null && activityId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useStickyNotesMutations(activityId: string) {
  const client = useQueryClient()
  const viewer = useViewerId()
  const boardKey = [...stickyNotesKeys.board(activityId), viewer] as const
  const refresh = () => client.invalidateQueries({ queryKey: stickyNotesKeys.activity(activityId) })

  return {
    updateBoard: useMutation({
      mutationFn: (body: UpdateStickyNotesRequest) => api.updateStickyNotes(activityId, body),
      onSuccess: refresh,
    }),
    createColumn: useMutation({
      mutationFn: (body: CreateStickyNoteColumnRequest) =>
        api.createStickyNoteColumn(activityId, body),
      onSuccess: refresh,
    }),
    updateColumn: useMutation({
      mutationFn: ({
        columnId,
        body,
      }: {
        readonly columnId: string
        readonly body: UpdateStickyNoteColumnRequest
      }) => api.updateStickyNoteColumn(activityId, columnId, body),
      onSuccess: refresh,
    }),
    deleteColumn: useMutation({
      mutationFn: (columnId: string) => api.deleteStickyNoteColumn(activityId, columnId),
      onSuccess: refresh,
    }),
    reorderColumns: useMutation({
      mutationFn: (columnIds: readonly string[]) =>
        api.reorderStickyNoteColumns(activityId, { column_ids: [...columnIds] }),
      onSuccess: refresh,
    }),
    createNote: useMutation({
      mutationFn: (body: CreateStickyNoteRequest) => api.createStickyNote(activityId, body),
      onSuccess: refresh,
    }),
    updateNote: useMutation({
      mutationFn: ({
        noteId,
        body,
      }: {
        readonly noteId: string
        readonly body: UpdateStickyNoteRequest
      }) => api.updateStickyNote(activityId, noteId, body),
      onSuccess: refresh,
    }),
    deleteNote: useMutation({
      mutationFn: (noteId: string) => api.deleteStickyNote(activityId, noteId),
      onSuccess: refresh,
    }),
    toggleVote: useMutation({
      mutationFn: (noteId: string) => api.toggleStickyNoteVote(activityId, noteId),
      onMutate: async (noteId) => {
        await client.cancelQueries({ queryKey: boardKey })
        const previous = client.getQueryData<StickyNotesBoard>(boardKey)
        if (previous !== undefined) {
          client.setQueryData<StickyNotesBoard>(
            boardKey,
            applyOptimisticNoteVote(previous, noteId),
          )
        }
        return { previous }
      },
      onError: (_err, _noteId, context) => {
        if (context?.previous !== undefined) {
          client.setQueryData<StickyNotesBoard>(boardKey, context.previous)
        }
      },
      onSettled: refresh,
    }),
  }
}
