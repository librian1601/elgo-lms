import { createContext, useContext } from 'react'
import type { SiteLocale, SiteSettings } from '../../api/types.ts'
import type { TranslationKey } from './locales/id.ts'
import type { TextDirection } from './storage.ts'

export type TranslationParams = Readonly<Record<string, string | number>>

export interface I18nContextValue {
  readonly locale: SiteLocale
  readonly dir: TextDirection
  readonly siteSettings: SiteSettings
  readonly canOverrideLocale: boolean
  readonly isSyncing: boolean
  readonly setLocale: (nextLocale: SiteLocale) => void
  readonly syncSiteSettings: (nextSettings: SiteSettings) => void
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
