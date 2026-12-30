import { useQuery } from '@tanstack/react-query'
import { getPortalHomepage } from '../api.ts'

export const homepageKeys = {
  public: ['homepage', 'public'] as const,
  admin: ['homepage', 'admin'] as const,
}

export function usePortalHomepageQuery() {
  return useQuery({
    queryKey: homepageKeys.public,
    queryFn: ({ signal }) => getPortalHomepage(signal),
    staleTime: 60_000,
    // The built-in home page takes its place at once.
    retry: false,
  })
}
