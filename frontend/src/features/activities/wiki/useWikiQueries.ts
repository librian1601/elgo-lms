import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import * as api from './api.ts'
import type {
  CreateWikiPageRequest,
  RevertWikiPageRequest,
  UpdateWikiPageRequest,
  UpdateWikiRequest,
} from './types.ts'

export const wikiKeys = {
  activity: (activityId: string) => ['wikis', activityId] as const,
  detail: (activityId: string) => ['wikis', activityId, 'detail'] as const,
  page: (activityId: string, pageId: string) => ['wikis', activityId, 'page', pageId] as const,
  versions: (activityId: string, pageId: string) =>
    ['wikis', activityId, 'page', pageId, 'versions'] as const,
  version: (activityId: string, pageId: string, versionNumber: number) =>
    ['wikis', activityId, 'page', pageId, 'version', versionNumber] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useWikiQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...wikiKeys.detail(activityId), viewer],
    queryFn: ({ signal }) => api.getWiki(activityId, signal),
    enabled: enabled && viewer !== null && activityId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useWikiPageQuery(activityId: string, pageId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...wikiKeys.page(activityId, pageId), viewer],
    queryFn: ({ signal }) => api.getWikiPage(activityId, pageId, signal),
    enabled: enabled && viewer !== null && activityId !== '' && pageId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useWikiPageVersionsQuery(activityId: string, pageId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...wikiKeys.versions(activityId, pageId), viewer],
    queryFn: ({ signal }) => api.listWikiPageVersions(activityId, pageId, signal),
    enabled: enabled && viewer !== null && activityId !== '' && pageId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useWikiPageVersionDetailQuery(
  activityId: string,
  pageId: string,
  versionNumber: number | null,
) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...wikiKeys.version(activityId, pageId, versionNumber ?? 0), viewer],
    queryFn: ({ signal }) => api.getWikiPageVersion(activityId, pageId, versionNumber ?? 1, signal),
    enabled: viewer !== null && activityId !== '' && pageId !== '' && versionNumber !== null && versionNumber >= 1,
    retry: false,
  })
}

export function useWikiMutations(activityId: string) {
  const client = useQueryClient()
  const refreshAll = () => client.invalidateQueries({ queryKey: wikiKeys.activity(activityId) })

  return {
    updateWiki: useMutation({
      mutationFn: (body: UpdateWikiRequest) => api.updateWiki(activityId, body),
      onSuccess: refreshAll,
    }),
    createPage: useMutation({
      mutationFn: (body: CreateWikiPageRequest) => api.createWikiPage(activityId, body),
      onSuccess: refreshAll,
    }),
    updatePage: useMutation({
      mutationFn: ({
        pageId,
        body,
      }: {
        readonly pageId: string
        readonly body: UpdateWikiPageRequest
      }) => api.updateWikiPage(activityId, pageId, body),
      onSuccess: refreshAll,
    }),
    setPageLock: useMutation({
      mutationFn: ({ pageId, locked }: { readonly pageId: string; readonly locked: boolean }) =>
        api.setWikiPageLock(activityId, pageId, { locked }),
      onSuccess: refreshAll,
    }),
    deletePage: useMutation({
      mutationFn: (pageId: string) => api.deleteWikiPage(activityId, pageId),
      onSuccess: () => client.invalidateQueries({ queryKey: wikiKeys.detail(activityId) }),
    }),
    revertVersion: useMutation({
      mutationFn: ({
        pageId,
        versionNumber,
        body,
      }: {
        readonly pageId: string
        readonly versionNumber: number
        readonly body?: RevertWikiPageRequest
      }) => api.revertWikiPageVersion(activityId, pageId, versionNumber, body),
      onSuccess: refreshAll,
    }),
  }
}
