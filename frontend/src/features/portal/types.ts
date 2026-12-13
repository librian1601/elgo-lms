import type { components } from '../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type PortalAnnouncement = Schemas['PortalAnnouncement']
export type PortalAnnouncementList = Schemas['PortalAnnouncementList']
export type CreatePortalAnnouncementRequest = Schemas['CreatePortalAnnouncementRequest']
export type UpdatePortalAnnouncementRequest = Schemas['UpdatePortalAnnouncementRequest']

export type PortalAgendaItem = Schemas['PortalAgendaItem']
export type PortalAgendaItemList = Schemas['PortalAgendaItemList']
export type CreatePortalAgendaItemRequest = Schemas['CreatePortalAgendaItemRequest']
export type UpdatePortalAgendaItemRequest = Schemas['UpdatePortalAgendaItemRequest']
