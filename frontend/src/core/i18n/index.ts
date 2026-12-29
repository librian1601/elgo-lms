export type {
  AcademicTermSettings,
  BuiltinLocale,
  LanguageBundle,
  LanguageImportMode,
  LanguagePackList,
  LanguagePackSummary,
  PatchAdminSiteSettingsRequest,
  PatchLanguagePackRequest,
  SiteLocale,
  SiteSettings,
  SupportedLocale,
  UpsertLanguagePackRequest,
} from '../../api/types.ts'
export { I18nProvider } from './I18nProvider.tsx'
export type { I18nProviderProps } from './I18nProvider.tsx'
export { LocaleScope } from './LocaleScope.tsx'
export type { LocaleScopeProps } from './LocaleScope.tsx'
export {
  invalidateLocaleDictionary,
  loadEnDictionary,
  preloadLocaleDictionary,
} from './translator.ts'
export { I18nContext, useI18n } from './i18nContext.ts'
export type { I18nContextValue, TranslationParams } from './i18nContext.ts'
export type { TranslationDictionary, TranslationKey } from './locales/id.ts'
export {
  fetchLanguageBundle,
  fetchSiteSettings,
  patchAdminSiteSettings,
  siteSettingsQueryKey,
  updateSiteSettings,
} from './siteApi.ts'
export {
  FALLBACK_LOCALE,
  extractCourseIdFromPathname,
  findSupportedLocale,
  resolveEffectiveLocale,
  resolveSiteLocale,
} from './localeResolver.ts'
export type { LocaleResolutionInput } from './localeResolver.ts'
export {
  DEFAULT_ACADEMIC_TERM,
  DEFAULT_SITE_SETTINGS,
  DEFAULT_SUPPORTED_LOCALES,
  LOCALE_DESCRIPTORS,
  SITE_SETTINGS_STORAGE_KEY,
  clearCachedSiteSettings,
  descriptorFromSupportedLocale,
  getLocaleBcp47,
  getLocaleDescriptor,
  getLocaleDirection,
} from './storage.ts'
export type { LocaleDescriptor, TextDirection } from './storage.ts'
