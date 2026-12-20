export type { SiteLocale, SiteSettings } from '../../api/types.ts'
export { I18nProvider } from './I18nProvider.tsx'
export type { I18nProviderProps } from './I18nProvider.tsx'
export { LocaleScope } from './LocaleScope.tsx'
export type { LocaleScopeProps } from './LocaleScope.tsx'
export { preloadLocaleDictionary } from './translator.ts'
export { I18nContext, useI18n } from './i18nContext.ts'
export type { I18nContextValue, TranslationParams } from './i18nContext.ts'
export type { TranslationDictionary, TranslationKey } from './locales/id.ts'
export { fetchSiteSettings, siteSettingsQueryKey, updateSiteSettings } from './siteApi.ts'
export {
  FALLBACK_LOCALE,
  extractCourseIdFromPathname,
  resolveEffectiveLocale,
  resolveSiteLocale,
} from './localeResolver.ts'
export type { LocaleResolutionInput } from './localeResolver.ts'
export {
  DEFAULT_SITE_SETTINGS,
  LOCALE_DESCRIPTORS,
  SITE_SETTINGS_STORAGE_KEY,
  clearCachedSiteSettings,
  getLocaleDirection,
} from './storage.ts'
export type { LocaleDescriptor, TextDirection } from './storage.ts'
