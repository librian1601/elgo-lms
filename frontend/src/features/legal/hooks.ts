import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getPublicLegalPage, listAdminLegalPages, updateAdminLegalPage } from './api.ts'
import type { LegalPage, LegalPageList, LegalPageSlug, UpdateLegalPageRequest } from './types.ts'

export const legalKeys = {
  all: ['legal'] as const,
  publicPage: (slug: LegalPageSlug) => ['legal', 'public', slug] as const,
  adminList: () => ['legal', 'admin', 'list'] as const,
}

export function usePublicLegalPageQuery(slug: LegalPageSlug) {
  return useQuery<LegalPage, Error>({
    queryKey: legalKeys.publicPage(slug),
    queryFn: ({ signal }) => getPublicLegalPage(slug, signal),
  })
}

export function useAdminLegalPagesQuery() {
  return useQuery<LegalPageList, Error>({
    queryKey: legalKeys.adminList(),
    queryFn: ({ signal }) => listAdminLegalPages(signal),
  })
}

export function useUpdateLegalPageMutation() {
  const queryClient = useQueryClient()
  return useMutation<
    LegalPage,
    Error,
    { readonly slug: LegalPageSlug; readonly body: UpdateLegalPageRequest }
  >({
    mutationFn: ({ slug, body }) => updateAdminLegalPage(slug, body),
    onSuccess: (saved) => {
      queryClient.setQueryData(legalKeys.publicPage(saved.slug), saved)
      void queryClient.invalidateQueries({ queryKey: legalKeys.adminList() })
    },
  })
}
