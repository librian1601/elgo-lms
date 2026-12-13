import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import * as api from '../api.ts'
import type { ListPortalAgendaParams, ListPortalAnnouncementsParams } from '../api.ts'
import type {
  CreatePortalAgendaItemRequest,
  CreatePortalAnnouncementRequest,
  UpdatePortalAgendaItemRequest,
  UpdatePortalAnnouncementRequest,
} from '../types.ts'

export const PORTAL_ADMIN_PAGE_SIZE = 20

export const portalKeys = {
  all: ['portal'] as const,
  announcements: ['portal', 'announcements'] as const,
  announcementList: (params: ListPortalAnnouncementsParams, viewer: string | null) =>
    [
      'portal',
      'announcements',
      'list',
      params.limit,
      params.offset,
      params.includeUnpublished === true,
      viewer,
    ] as const,
  announcementItem: (id: string, viewer: string | null) =>
    ['portal', 'announcements', 'item', id, viewer] as const,
  agenda: ['portal', 'agenda'] as const,
  agendaList: (params: ListPortalAgendaParams, viewer: string | null) =>
    [
      'portal',
      'agenda',
      'list',
      params.limit,
      params.offset,
      params.includeUnpublished === true,
      params.upcoming === true,
      viewer,
    ] as const,
  agendaItem: (id: string, viewer: string | null) =>
    ['portal', 'agenda', 'item', id, viewer] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function usePortalAnnouncementsQuery(
  params: ListPortalAnnouncementsParams,
  enabled = true,
) {
  const viewer = useViewerId()
  const keyViewer = params.includeUnpublished === true ? viewer : null
  return useQuery({
    queryKey: portalKeys.announcementList(params, keyViewer),
    queryFn: ({ signal }) => api.listPortalAnnouncements(params, signal),
    enabled: enabled && (params.includeUnpublished !== true || viewer !== null),
    staleTime: 30_000,
    retry: false,
  })
}

export function usePortalAnnouncementQuery(announcementId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: portalKeys.announcementItem(announcementId, viewer),
    queryFn: ({ signal }) => api.findPortalAnnouncement(announcementId, signal),
    enabled: enabled && viewer !== null && announcementId !== '',
    retry: false,
  })
}

export function usePortalAgendaQuery(params: ListPortalAgendaParams, enabled = true) {
  const viewer = useViewerId()
  const keyViewer = params.includeUnpublished === true ? viewer : null
  return useQuery({
    queryKey: portalKeys.agendaList(params, keyViewer),
    queryFn: ({ signal }) => api.listPortalAgendaItems(params, signal),
    enabled: enabled && (params.includeUnpublished !== true || viewer !== null),
    staleTime: 30_000,
    retry: false,
  })
}

export function usePortalAgendaItemQuery(agendaId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: portalKeys.agendaItem(agendaId, viewer),
    queryFn: ({ signal }) => api.findPortalAgendaItem(agendaId, signal),
    enabled: enabled && viewer !== null && agendaId !== '',
    retry: false,
  })
}

export function usePortalAnnouncementMutations() {
  const client = useQueryClient()
  const refresh = () => client.invalidateQueries({ queryKey: portalKeys.announcements })

  return {
    create: useMutation({
      mutationFn: (body: CreatePortalAnnouncementRequest) => api.createPortalAnnouncement(body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({
        id,
        body,
      }: {
        readonly id: string
        readonly body: UpdatePortalAnnouncementRequest
      }) => api.updatePortalAnnouncement(id, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (id: string) => api.deletePortalAnnouncement(id),
      onSuccess: refresh,
    }),
  }
}

export function usePortalAgendaMutations() {
  const client = useQueryClient()
  const refresh = () => client.invalidateQueries({ queryKey: portalKeys.agenda })

  return {
    create: useMutation({
      mutationFn: (body: CreatePortalAgendaItemRequest) => api.createPortalAgendaItem(body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({
        id,
        body,
      }: {
        readonly id: string
        readonly body: UpdatePortalAgendaItemRequest
      }) => api.updatePortalAgendaItem(id, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (id: string) => api.deletePortalAgendaItem(id),
      onSuccess: refresh,
    }),
  }
}
