import type { components } from '../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type PortalHomepage = Schemas['PortalHomepage']
export type HomepageLayout = Schemas['HomepageLayout']
export type HomepageSection = Schemas['HomepageSection']
export type HomepageColumn = Schemas['HomepageColumn']
export type HomepageWidget = Schemas['HomepageWidget']
export type HomepageStats = Schemas['HomepageStats']
export type HomepageFeatureIcon = Schemas['HomepageFeatureIcon']

export type SectionLayout = HomepageSection['layout']
export type SectionSurface = HomepageSection['surface']
export type WidgetType = HomepageWidget['type']

/** The widget of one type, with the properties of that type. */
export type WidgetOf<T extends WidgetType> = Extract<HomepageWidget, { type: T }>
export type WidgetProps<T extends WidgetType> = WidgetOf<T>['props']
