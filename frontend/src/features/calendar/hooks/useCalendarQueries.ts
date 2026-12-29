import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  getCalendarFeedTokenApi,
  listCalendarEventsApi,
  revokeCalendarFeedTokenApi,
  rotateCalendarFeedTokenApi,
} from '../api.ts'
import type {
  CalendarEventList,
  CalendarEventsQueryParams,
  CalendarFeedTokenIssued,
  CalendarFeedTokenStatus,
} from '../types.ts'

export const calendarQueryKeys = {
  all: ['calendar'] as const,
  events: (params: CalendarEventsQueryParams) => [...calendarQueryKeys.all, 'events', params] as const,
  feedToken: () => [...calendarQueryKeys.all, 'feed-token'] as const,
}

export function useCalendarEventsQuery(params: CalendarEventsQueryParams, enabled = true) {
  return useQuery<CalendarEventList, Error>({
    queryKey: calendarQueryKeys.events(params),
    queryFn: ({ signal }) => listCalendarEventsApi(params, signal),
    enabled,
    staleTime: 60_000,
  })
}

export function useCalendarFeedTokenQuery(enabled = true) {
  return useQuery<CalendarFeedTokenStatus, Error>({
    queryKey: calendarQueryKeys.feedToken(),
    queryFn: ({ signal }) => getCalendarFeedTokenApi(signal),
    enabled,
    staleTime: 60_000,
  })
}

export function useRotateCalendarFeedTokenMutation() {
  const queryClient = useQueryClient()
  return useMutation<CalendarFeedTokenIssued, Error, void>({
    mutationFn: rotateCalendarFeedTokenApi,
    onSuccess: (issued) => {
      queryClient.setQueryData<CalendarFeedTokenStatus>(calendarQueryKeys.feedToken(), {
        has_token: true,
        created_at: issued.created_at,
        updated_at: issued.updated_at,
      })
    },
  })
}

export function useRevokeCalendarFeedTokenMutation() {
  const queryClient = useQueryClient()
  return useMutation<void, Error, void>({
    mutationFn: revokeCalendarFeedTokenApi,
    onSuccess: () => {
      queryClient.setQueryData<CalendarFeedTokenStatus>(calendarQueryKeys.feedToken(), {
        has_token: false,
      })
    },
  })
}
