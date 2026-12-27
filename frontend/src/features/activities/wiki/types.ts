import type { components } from '../../../api/generated/schema.d.ts'

export type WikiAuthor = components['schemas']['WikiAuthor']
export type WikiPageSummary = components['schemas']['WikiPageSummary']
export type Wiki = components['schemas']['Wiki']
export type CreateWikiRequest = components['schemas']['CreateWikiRequest']
export type UpdateWikiRequest = components['schemas']['UpdateWikiRequest']
export type WikiPage = components['schemas']['WikiPage']
export type CreateWikiPageRequest = components['schemas']['CreateWikiPageRequest']
export type UpdateWikiPageRequest = components['schemas']['UpdateWikiPageRequest']
export type SetWikiPageLockRequest = components['schemas']['SetWikiPageLockRequest']
export type WikiPageVersionSummary = components['schemas']['WikiPageVersionSummary']
export type WikiPageVersionList = components['schemas']['WikiPageVersionList']
export type WikiPageVersionDetail = components['schemas']['WikiPageVersionDetail']
export type RevertWikiPageRequest = components['schemas']['RevertWikiPageRequest']

export interface WikiPageDraft {
  readonly title: string
  readonly slug: string
  readonly contentHtml: string
  readonly editSummary: string
}
