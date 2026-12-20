import { createContext, useContext } from 'react'
import type { SiteLocale, SiteSettings } from '../../api/types.ts'
import type { TranslationKey } from './locales/id.ts'
import type { TextDirection } from './storage.ts'

export type TranslationParams = Readonly<Record<string, string | number>>

export interface I18nContextValue {
  /**
   * Effective UI locale resolved in priority order:
   * `course.force_language` -> `user.preferred_language` -> `siteSettings.default_locale`.
   */
  readonly locale: SiteLocale
  readonly dir: TextDirection
  readonly siteSettings: SiteSettings
  /** Forced locale of the active course workspace, or null outside / unforced. */
  readonly courseForceLanguage: SiteLocale | null
  readonly setCourseForceLanguage: (locale: SiteLocale | null) => void
  readonly isSyncing: boolean
  /**
   * Applies settings an administrator has just saved with PUT /api/v1/site, so
   * the interface updates immediately without a reload. Only Site Administration
   * calls it; the server enforces who may save.
   */
  readonly applySiteSettings: (savedSettings: SiteSettings) => Promise<void>
  readonly t: (key: TranslationKey, params?: TranslationParams) => string
  readonly formatDate: (value: string | Date, options?: Intl.DateTimeFormatOptions) => string
  readonly formatNumber: (value: number, options?: Intl.NumberFormatOptions) => string
}

export const I18nContext = createContext<I18nContextValue | null>(null)

export function useI18n(): I18nContextValue {
  const context = useContext(I18nContext)
  if (context === null) {
    throw new Error('useI18n must be used within an I18nProvider')
  }
  return context
}
