import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type AdminHomepage = Schemas['AdminHomepage']
export type HomepageMedia = Schemas['HomepageMedia']
export type SaveHomepageDraftRequest = Schemas['SaveHomepageDraftRequest']
export type PublishHomepageRequest = Schemas['PublishHomepageRequest']
