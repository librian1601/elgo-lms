import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type TrashEntityType = Schemas['TrashEntityType']
export type TrashTypeFilter = Schemas['TrashTypeFilter']
export type TrashRestoreBlocker = Schemas['TrashRestoreBlocker']
export type TrashPurgeBlocker = Schemas['TrashPurgeBlocker']
export type TrashItem = Schemas['TrashItem']
export type TrashCounts = Schemas['TrashCounts']
export type TrashList = Schemas['TrashList']
export type TrashSettings = Schemas['TrashSettings']
export type UpdateTrashSettingsRequest = Schemas['UpdateTrashSettingsRequest']
export type EmptyTrashRequest = Schemas['EmptyTrashRequest']
export type EmptyTrashResult = Schemas['EmptyTrashResult']
export type TrashPurgeFailure = Schemas['TrashPurgeFailure']
export type TrashPurgeResult = Schemas['TrashPurgeResult']
