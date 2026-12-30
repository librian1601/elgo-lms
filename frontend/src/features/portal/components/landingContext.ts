import type { ThemeMode } from '../../../core/theme/index.ts'

/** What the extension slots of the home page are told. */
export interface LandingContext extends Record<string, unknown> {
  readonly page: 'portal-landing'
  readonly isAuthenticated: boolean
  readonly themeMode: ThemeMode
  readonly editMode: boolean
}
