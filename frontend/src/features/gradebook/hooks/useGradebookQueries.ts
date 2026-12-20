import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useViewerId } from '../../activities/hooks/useActivityQueries.ts'
import * as api from '../api.ts'
import type {
  CreateGradeCategoryRequest,
  CreateGradeItemRequest,
  SetGradeEntryRequest,
  UpdateGradeCategoryRequest,
  UpdateGradeItemRequest,
} from '../types.ts'

export const gradebookKeys = {
  course: (courseId: string) => ['gradebook', courseId] as const,
  matrix: (courseId: string) => ['gradebook', courseId, 'matrix'] as const,
  mine: (courseId: string) => ['gradebook', courseId, 'mine'] as const,
}

/** The whole matrix, or the students of one group. */
export function useGradebookQuery(courseId: string, groupId?: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...gradebookKeys.matrix(courseId), viewer, groupId ?? null],
    queryFn: ({ signal }) => api.getGradebook(courseId, signal, groupId),
    enabled: viewer !== null,
    // A changed group filter keeps the table on screen until the next one arrives.
    placeholderData: keepPreviousData,
    // Grades arrive from assignments and quizzes while the page is open.
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useMyGradebookQuery(courseId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...gradebookKeys.mine(courseId), viewer],
    queryFn: ({ signal }) => api.getMyGradebook(courseId, signal),
    enabled: viewer !== null,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

/** Every change moves final grades, so each one reloads the whole gradebook. */
function useRefresh(courseId: string) {
  const client = useQueryClient()
  return () => client.invalidateQueries({ queryKey: gradebookKeys.course(courseId) })
}

export function useSetEntryMutation(courseId: string) {
  const refresh = useRefresh(courseId)
  return useMutation({
    mutationFn: (input: {
      readonly itemId: string
      readonly userId: string
      readonly body: SetGradeEntryRequest
    }) => api.setEntry(input.itemId, input.userId, input.body),
    onSettled: refresh,
  })
}

export function useCreateCategoryMutation(courseId: string) {
  const refresh = useRefresh(courseId)
  return useMutation({
    mutationFn: (body: CreateGradeCategoryRequest) => api.createCategory(courseId, body),
    onSettled: refresh,
  })
}

export function useUpdateCategoryMutation(courseId: string) {
  const refresh = useRefresh(courseId)
  return useMutation({
    mutationFn: (input: { readonly categoryId: string; readonly body: UpdateGradeCategoryRequest }) =>
      api.updateCategory(input.categoryId, input.body),
    onSettled: refresh,
  })
}

export function useDeleteCategoryMutation(courseId: string) {
  const refresh = useRefresh(courseId)
  return useMutation({
    mutationFn: (categoryId: string) => api.deleteCategory(categoryId),
    onSettled: refresh,
  })
}

export function useCreateItemMutation(courseId: string) {
  const refresh = useRefresh(courseId)
  return useMutation({
    mutationFn: (body: CreateGradeItemRequest) => api.createItem(courseId, body),
    onSettled: refresh,
  })
}

export function useUpdateItemMutation(courseId: string) {
  const refresh = useRefresh(courseId)
  return useMutation({
    mutationFn: (input: { readonly itemId: string; readonly body: UpdateGradeItemRequest }) =>
      api.updateItem(input.itemId, input.body),
    onSettled: refresh,
  })
}

/** Moves run as one or more PATCHes; the gradebook reloads once they all end. */
export function useMoveItemsMutation(courseId: string) {
  const refresh = useRefresh(courseId)
  return useMutation({
    mutationFn: (moves: ReadonlyArray<{ readonly itemId: string; readonly position: number }>) =>
      Promise.all(moves.map((move) => api.updateItem(move.itemId, { position: move.position }))),
    onSettled: refresh,
  })
}

export function useDeleteItemMutation(courseId: string) {
  const refresh = useRefresh(courseId)
  return useMutation({
    mutationFn: (itemId: string) => api.deleteItem(itemId),
    onSettled: refresh,
  })
}
