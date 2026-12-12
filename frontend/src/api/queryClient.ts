import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { reportSetupRequired, retryUnlessSetupRequired } from '../core/setup/setupMode.ts'

// Any request may be the first to learn that the backend is in Setup Mode.
export const queryClient = new QueryClient({
  queryCache: new QueryCache({ onError: reportSetupRequired }),
  mutationCache: new MutationCache({ onError: reportSetupRequired }),
  defaultOptions: {
    queries: {
      refetchOnWindowFocus: false,
      retry: retryUnlessSetupRequired(3),
    },
  },
})
