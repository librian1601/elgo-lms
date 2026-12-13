import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import * as api from './api.ts'
import type { Choice } from './types.ts'

export const choiceKeys = {
  detail: (activityId: string) => ['choices', 'detail', activityId] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useChoiceQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...choiceKeys.detail(activityId), viewer],
    queryFn: ({ signal }) => api.getChoice(activityId, signal),
    enabled: enabled && viewer !== null && activityId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useSubmitChoiceResponseMutation(activityId: string) {
  const client = useQueryClient()
  const viewer = useViewerId()
  const key = [...choiceKeys.detail(activityId), viewer]

  return useMutation({
    mutationFn: (optionIds: readonly string[]) =>
      api.submitChoiceResponse(activityId, { option_ids: [...optionIds] }),
    onSuccess: (updated: Choice) => {
      client.setQueryData<Choice>(key, updated)
    },
  })
}
